// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package webtests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/healthaudit"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web/handler"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

func healthcareAuditFixture(t *testing.T) (*echo.Echo, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "access.jsonl")
	require.NoError(t, os.WriteFile(path, nil, 0600))
	for key, val := range map[config.Key]any{
		config.HealthcareEnabled: true, config.HealthcareAuditFile: path,
		config.ServiceEnableLinkSharing: false, config.ServiceEnableCaldav: false,
		config.WebhooksEnabled: false, config.PluginsEnabled: false, config.SentryEnabled: false, config.SentryFrontendEnabled: false,
	} {
		old := key.Get()
		key.Set(val)
		t.Cleanup(func() { key.Set(old) })
	}
	e, err := setupTestEnv()
	require.NoError(t, err)
	return e, path
}

func TestHealthcareAccessAuditReadDenialAndUnavailableSink(t *testing.T) {
	e, path := healthcareAuditFixture(t)
	// Synthetic data only. The project belongs to user1 and it cannot be shared.
	const marker = "SyntheticSensitiveTitleNeverLog"
	rec := adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1,
		`{"title":"SyntheticSensitiveTitleNeverLog","area_visibility":"private"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var area models.Project
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &area))
	uri := "/api/v2/projects/" + strconv.FormatInt(area.ID, 10)
	rec = adminReq(t, e, http.MethodGet, uri, &testuser1, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), marker)
	rec = adminReq(t, e, http.MethodGet, uri, &testuser2, "")
	require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, rec.Code)
	denial := rec.Code
	assert.NotContains(t, rec.Body.String(), marker)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), marker)
	var successful, denied bool
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var event healthaudit.Event
		require.NoError(t, json.Unmarshal([]byte(line), &event))
		if event.Method == http.MethodGet && event.Stage == "response_admitted" && event.ObjectIDs["id"] == area.ID {
			successful = successful || (event.ActorID == testuser1.ID && event.Status == http.StatusOK)
			denied = denied || (event.ActorID == testuser2.ID && event.Status == denial)
		}
	}
	assert.True(t, successful, "missing authenticated read decision")
	assert.True(t, denied, "missing denied read decision")
	require.NoError(t, os.Remove(path))
	rec = adminReq(t, e, http.MethodGet, uri, &testuser1, "")
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.NotContains(t, rec.Body.String(), marker)
}

func TestHealthcareTaskCollectionAttribution(t *testing.T) {
	e, path := healthcareAuditFixture(t)
	lastDecision := func(t *testing.T, actorID int64) healthaudit.Event {
		t.Helper()
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "SyntheticPrivateQueryNoMatch")
		assert.NotContains(t, string(raw), "task #")
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		require.NotEmpty(t, lines)
		var event healthaudit.Event
		require.NoError(t, json.Unmarshal([]byte(lines[len(lines)-1]), &event))
		require.Equal(t, "response_admitted", event.Stage)
		require.Equal(t, actorID, event.ActorID)
		return event
	}
	for _, route := range []string{
		"/api/v2/tasks?per_page=2",
		"/api/v2/projects/1/tasks?per_page=2",
		"/api/v2/projects/1/views/1/tasks?per_page=2",
		"/api/v2/projects/1/views/4/buckets/tasks",
		"/api/v2/projects/1/tasks?q=SyntheticPrivateQueryNoMatch",
	} {
		t.Run(route, func(t *testing.T) {
			rec := adminReq(t, e, http.MethodGet, route, &testuser1, "")
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			ids := []int64{}
			if strings.Contains(route, "/buckets/") {
				var body struct {
					Items []*models.Bucket `json:"items"`
				}
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				for _, bucket := range body.Items {
					for _, task := range bucket.Tasks {
						ids = append(ids, task.ID)
					}
				}
			} else {
				var body struct {
					Items []*models.Task `json:"items"`
				}
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				for _, task := range body.Items {
					ids = append(ids, task.ID)
				}
			}
			event := lastDecision(t, testuser1.ID)
			require.Equal(t, http.StatusOK, event.Status)
			require.NotNil(t, event.TaskCollection)
			assert.Equal(t, ids, event.TaskCollection.TopLevelTaskIDs)
			if strings.Contains(route, "SyntheticPrivateQueryNoMatch") {
				assert.Empty(t, ids)
			} else {
				assert.NotEmpty(t, ids)
			}
		})
	}
	rec := adminReq(t, e, http.MethodGet, "/api/v2/projects/2/tasks", &testuser1, "")
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	event := lastDecision(t, testuser1.ID)
	assert.Equal(t, http.StatusForbidden, event.Status)
	assert.Nil(t, event.TaskCollection)

	// Both users search the identical synthetic marker; only the owner sees
	// their actual private task ID. The other user's empty admitted collection
	// must not contain an ID derived from query, total, or unfiltered rows.
	const marker = "SyntheticPrivateCollectionTask"
	rec = adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1,
		`{"title":"SyntheticPrivateCollectionArea","area_visibility":"private"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var area models.Project
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &area))
	rec = adminReq(t, e, http.MethodPost, "/api/v2/projects/"+strconv.FormatInt(area.ID, 10)+"/tasks", &testuser1,
		`{"title":"SyntheticPrivateCollectionTask"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var task models.Task
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
	rec = adminReq(t, e, http.MethodGet, "/api/v2/tasks?q="+marker, &testuser1, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), marker)
	event = lastDecision(t, testuser1.ID)
	require.NotNil(t, event.TaskCollection)
	assert.Equal(t, []int64{task.ID}, event.TaskCollection.TopLevelTaskIDs)
	rec = adminReq(t, e, http.MethodGet, "/api/v2/tasks?q="+marker, &testuser2, "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), marker)
	event = lastDecision(t, testuser2.ID)
	require.NotNil(t, event.TaskCollection)
	assert.Empty(t, event.TaskCollection.TopLevelTaskIDs)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), marker)
	assert.NotContains(t, string(raw), "SyntheticPrivateCollectionArea")
}

func TestHealthcareTaskCreateTransactionalReceipt(t *testing.T) {
	t.Run("committed task and matching receipt", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		const marker = "SyntheticSensitiveCreateCommitted"
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects/1/tasks", &testuser1,
			`{"title":"SyntheticSensitiveCreateCommitted"}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		var task models.Task
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
		db.AssertExists(t, "tasks", map[string]any{"id": task.ID, "project_id": 1, "title": marker}, false)
		db.AssertExists(t, "healthcare_task_create_receipts", map[string]any{
			"request_id": id, "actor_id": testuser1.ID, "task_id": task.ID, "project_id": task.ProjectID,
		}, false)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), marker)
		assert.Contains(t, string(raw), `"outcome":"committed"`)
		assert.Contains(t, string(raw), `"request_id":"`+id+`"`)
	})
	t.Run("receipt insert fails after model create and task is rolled back", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		// Remove the actual receipt table in disposable test DB to make the
		// same-session INSERT fail. Restore it for the following tests.
		require.NoError(t, engine.DropTables(healthaudit.TaskCreateReceipt{}))
		t.Cleanup(func() { require.NoError(t, engine.Sync2(healthaudit.TaskCreateReceipt{})) })
		events.ClearDispatchedEvents()
		const marker = "SyntheticTaskMustRollBack"
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects/1/tasks", &testuser1,
			`{"title":"SyntheticTaskMustRollBack"}`)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		db.AssertMissing(t, "tasks", map[string]any{"title": marker})
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskCreatedEvent{}).Name()))
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), marker)
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
		assert.Contains(t, string(raw), `"outcome":"not_confirmed"`)
	})
	t.Run("rollback after successful receipt insert removes both rows", func(t *testing.T) {
		_, _ = healthcareAuditFixture(t)
		const id = "fedcba9876543210fedcba9876543210"
		ctx, capture := healthaudit.WithTaskCreateCapture(context.Background(), id)
		task := &models.Task{Title: "SyntheticRollbackAfterReceipt", ProjectID: 1}
		events.ClearDispatchedEvents()
		injected := errors.New("synthetic failure after receipt insert")
		err := handler.DoCreateWithBeforeCommit(ctx, task, &testuser1, func(s *xorm.Session) error {
			require.NoError(t, capture.Record(s, testuser1.ID, task.ID, task.ProjectID))
			return injected
		})
		require.ErrorIs(t, err, injected)
		require.Positive(t, task.ID)
		db.AssertMissing(t, "tasks", map[string]any{"id": task.ID})
		db.AssertMissing(t, "healthcare_task_create_receipts", map[string]any{"request_id": id})
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskCreatedEvent{}).Name()))
		assert.Equal(t, "not_confirmed", capture.Decision().Outcome)
	})
	t.Run("permission denial has no receipt", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects/2/tasks", &testuser1,
			`{"title":"SyntheticForbiddenTask"}`)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		db.AssertMissing(t, "healthcare_task_create_receipts", map[string]any{"request_id": id})
		db.AssertMissing(t, "tasks", map[string]any{"title": "SyntheticForbiddenTask"})
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
	})
	t.Run("postcommit audit outage preserves receipt but suppresses response", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		const marker = "SyntheticCommittedWhileSinkUnavailable"
		// Inject failure at the actual router response header boundary, after
		// the create handler and DB commit have both run. Preserve the attempt.
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				if c.Request().Method == http.MethodPost && c.Path() == "/api/v2/projects/:project/tasks" {
					r, err := echo.UnwrapResponse(c.Response())
					require.NoError(t, err)
					r.ResponseWriter = &healthcareSinkRemovalWriter{
						ResponseWriter: r.ResponseWriter,
						remove:         func() { require.NoError(t, os.Rename(path, path+".unavailable")) },
					}
				}
				return next(c)
			}
		})
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects/1/tasks", &testuser1,
			`{"title":"SyntheticCommittedWhileSinkUnavailable"}`)
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Body.String())
		assert.Equal(t, "true", rec.Header().Get("X-ADHdo-Reconcile-Before-Retry"))
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		var receipt healthaudit.TaskCreateReceipt
		found, err := engine.ID(id).Get(&receipt)
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, id, receipt.RequestID)
		assert.Equal(t, testuser1.ID, receipt.ActorID)
		db.AssertExists(t, "tasks", map[string]any{"id": receipt.TaskID, "project_id": receipt.ProjectID, "title": marker}, false)
		count, err := engine.Where("title = ?", marker).Count(&models.Task{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), count, "no automatic duplicate creation")
		raw, err := os.ReadFile(path + ".unavailable")
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"request_id":"`+id+`"`)
		assert.Contains(t, string(raw), `"stage":"attempt"`)
		assert.NotContains(t, string(raw), "response_admitted")
		assert.NotContains(t, string(raw), marker)
	})
}

type healthcareSinkRemovalWriter struct {
	http.ResponseWriter
	remove func()
	status int
}

func (w *healthcareSinkRemovalWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = http.StatusCreated
	}
	if status == w.status && w.remove != nil {
		w.remove()
		w.remove = nil
	}
	w.ResponseWriter.WriteHeader(status)
}

func TestHealthcareTaskChangeReceipts(t *testing.T) {
	mustReadReceipt := func(t *testing.T, rec *httptest.ResponseRecorder, taskID, projectID int64, operation string) string {
		t.Helper()
		requestID := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, requestID, 32)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		var receipt healthaudit.TaskChangeReceipt
		found, err := engine.ID(requestID).Get(&receipt)
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, taskID, receipt.TaskID)
		assert.Equal(t, projectID, receipt.ProjectID)
		assert.Equal(t, testuser1.ID, receipt.ActorID)
		assert.Equal(t, operation, receipt.Operation)
		n, err := engine.Where("request_id = ?", requestID).Count(&healthaudit.TaskChangeReceipt{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), n)
		return requestID
	}
	t.Run("direct PUT uses persisted destination project", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		read := adminReq(t, e, http.MethodGet, "/api/v2/tasks/3", &testuser1, "")
		require.Equal(t, http.StatusOK, read.Code, read.Body.String())
		var body map[string]any
		require.NoError(t, json.Unmarshal(read.Body.Bytes(), &body))
		body["title"] = "SyntheticPutPrivateText"
		body["project_id"] = 7
		data, err := json.Marshal(body)
		require.NoError(t, err)
		rec := adminReq(t, e, http.MethodPut, "/api/v2/tasks/3", &testuser1, string(data))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		id := mustReadReceipt(t, rec, 3, 7, "put")
		db.AssertExists(t, "tasks", map[string]any{"id": 3, "project_id": 7, "title": "SyntheticPutPrivateText"}, false)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"receipt_request_id":"`+id+`"`)
		assert.Contains(t, string(raw), `"outcome":"committed"`)
		assert.NotContains(t, string(raw), "SyntheticPutPrivateText")
	})
	t.Run("PATCH internal PUT and outer response share one receipt", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		rec := humaRequest(t, e, http.MethodPatch, "/api/v2/tasks/1", `{"title":"SyntheticPatchPrivateText"}`, humaTokenFor(t, &testuser1), "application/merge-patch+json")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		id := mustReadReceipt(t, rec, 1, 1, "patch")
		db.AssertExists(t, "tasks", map[string]any{"id": 1, "title": "SyntheticPatchPrivateText"}, false)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		n, err := engine.Where("task_id = ?", 1).Count(&healthaudit.TaskChangeReceipt{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), n, "one actual task change and receipt, not one per internal dispatch")
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "SyntheticPatchPrivateText")
		var outer, inner bool
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			var ev healthaudit.Event
			require.NoError(t, json.Unmarshal([]byte(line), &ev))
			if ev.Stage == "response_admitted" && ev.TaskChange != nil && ev.TaskChange.Outcome == "committed" {
				assert.Equal(t, id, ev.TaskChange.ReceiptRequestID)
				assert.Equal(t, int64(1), ev.TaskChange.TaskID)
				outer = outer || (ev.Method == http.MethodPatch && ev.RequestID == id)
				inner = inner || ev.Method == http.MethodPut
			}
		}
		assert.True(t, outer, "outer PATCH missing committed decision")
		assert.True(t, inner, "internal PUT missing committed correlated decision")
	})
	t.Run("unchanged PATCH returns 304 without receipt or false commit", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		rec := humaRequest(t, e, http.MethodPatch, "/api/v2/tasks/1", `{}`, humaTokenFor(t, &testuser1), "application/merge-patch+json")
		require.Equal(t, http.StatusNotModified, rec.Code, rec.Body.String())
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		db.AssertMissing(t, "healthcare_task_change_receipts", map[string]any{"request_id": id})
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"outcome":"not_modified"`)
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
	})
	t.Run("DELETE records actual soft-deleted task and project", func(t *testing.T) {
		e, _ := healthcareAuditFixture(t)
		rec := adminReq(t, e, http.MethodDelete, "/api/v2/tasks/2", &testuser1, "")
		require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Body.String())
		mustReadReceipt(t, rec, 2, 1, "delete")
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		var task models.Task
		found, err := engine.Unscoped().ID(2).Get(&task)
		require.NoError(t, err)
		require.True(t, found)
		assert.False(t, task.DeletedAt.IsZero())
	})
	t.Run("denied task changes do not create receipts", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
			body := ""
			ct := ""
			if method != http.MethodDelete {
				body = `{"title":"SyntheticDeniedChange"}`
			}
			if method == http.MethodPatch {
				ct = "application/merge-patch+json"
			}
			rec := humaRequest(t, e, method, "/api/v2/tasks/14", body, humaTokenFor(t, &testuser1), ct)
			require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
			require.Len(t, id, 32)
			db.AssertMissing(t, "healthcare_task_change_receipts", map[string]any{"request_id": id})
		}
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "SyntheticDeniedChange")
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
	})
	t.Run("receipt write failure rolls back PATCH and DELETE", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		require.NoError(t, engine.DropTables(healthaudit.TaskChangeReceipt{}))
		t.Cleanup(func() { require.NoError(t, engine.Sync2(healthaudit.TaskChangeReceipt{})) })
		events.ClearDispatchedEvents()
		rec := humaRequest(t, e, http.MethodPatch, "/api/v2/tasks/1", `{"title":"SyntheticMustRollbackPatch"}`, humaTokenFor(t, &testuser1), "application/merge-patch+json")
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		db.AssertExists(t, "tasks", map[string]any{"id": 1, "title": "task #1"}, false)
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskUpdatedEvent{}).Name()))
		rec = adminReq(t, e, http.MethodDelete, "/api/v2/tasks/2", &testuser1, "")
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		var task models.Task
		found, err := engine.Unscoped().ID(2).Get(&task)
		require.NoError(t, err)
		require.True(t, found)
		assert.True(t, task.DeletedAt.IsZero())
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskDeletedEvent{}).Name()))
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
		assert.NotContains(t, string(raw), "SyntheticMustRollbackPatch")
	})
	t.Run("rollback after successful update or delete receipt removes both changes", func(t *testing.T) {
		_, _ = healthcareAuditFixture(t)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		for i, operation := range []string{"put", "delete"} {
			id := int64(i + 1)
			requestID := strings.Repeat(strconv.Itoa(i+1), 32)
			ctx, capture := healthaudit.WithTaskChangeCapture(context.Background(), requestID, operation, id)
			injected := errors.New("synthetic failure after receipt insert")
			callback := func(s *xorm.Session) error {
				var persisted models.Task
				found, err := s.Unscoped().ID(id).Cols("id", "project_id", "deleted_at").Get(&persisted)
				require.NoError(t, err)
				require.True(t, found)
				require.NoError(t, capture.Record(s, testuser1.ID, persisted.ID, persisted.ProjectID))
				return injected
			}
			events.ClearDispatchedEvents()
			if operation == "put" {
				task := &models.Task{ID: id, Title: "SyntheticHookRollback"}
				err = handler.DoUpdateWithBeforeCommit(ctx, task, &testuser1, callback)
				assert.Empty(t, events.GetDispatchedEvents((&models.TaskUpdatedEvent{}).Name()))
			} else {
				err = handler.DoDeleteWithBeforeCommit(ctx, &models.Task{ID: id}, &testuser1, callback)
				assert.Empty(t, events.GetDispatchedEvents((&models.TaskDeletedEvent{}).Name()))
			}
			require.ErrorIs(t, err, injected)
			db.AssertMissing(t, "healthcare_task_change_receipts", map[string]any{"request_id": requestID})
			assert.Equal(t, "not_confirmed", capture.Decision(false).Outcome)
			var task models.Task
			found, err := engine.Unscoped().ID(id).Get(&task)
			require.NoError(t, err)
			require.True(t, found)
			assert.True(t, task.DeletedAt.IsZero())
			assert.NotEqual(t, "SyntheticHookRollback", task.Title)
		}
	})
	for _, operation := range []string{"patch", "delete"} {
		t.Run("postcommit sink outage "+operation, func(t *testing.T) {
			e, path := healthcareAuditFixture(t)
			// For PATCH remove it during the trusted inner PUT's actual
			// response boundary; outer PATCH must not lose the receipt ID.
			method, status, taskID := http.MethodPut, http.StatusOK, int64(1)
			if operation == "delete" {
				method, status, taskID = http.MethodDelete, http.StatusNoContent, 2
			}
			e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c *echo.Context) error {
					if c.Request().Method == method && c.Path() == "/api/v2/tasks/:task" {
						r, err := echo.UnwrapResponse(c.Response())
						require.NoError(t, err)
						r.ResponseWriter = &healthcareSinkRemovalWriter{ResponseWriter: r.ResponseWriter, status: status, remove: func() { require.NoError(t, os.Rename(path, path+".unavailable")) }}
					}
					return next(c)
				}
			})
			var rec *httptest.ResponseRecorder
			if operation == "patch" {
				rec = humaRequest(t, e, http.MethodPatch, "/api/v2/tasks/1", `{"title":"SyntheticCommittedPatchSinkDown"}`, humaTokenFor(t, &testuser1), "application/merge-patch+json")
			} else {
				rec = adminReq(t, e, http.MethodDelete, "/api/v2/tasks/2", &testuser1, "")
			}
			require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
			assert.Empty(t, rec.Body.String())
			assert.Equal(t, "true", rec.Header().Get("X-ADHdo-Reconcile-Before-Retry"))
			id := mustReadReceipt(t, rec, taskID, 1, operation)
			engine, err := db.CreateTestEngine()
			require.NoError(t, err)
			var task models.Task
			found, err := engine.Unscoped().ID(taskID).Get(&task)
			require.NoError(t, err)
			require.True(t, found)
			if operation == "patch" {
				assert.Equal(t, "SyntheticCommittedPatchSinkDown", task.Title)
			} else {
				assert.False(t, task.DeletedAt.IsZero())
			}
			n, err := engine.Where("task_id = ?", taskID).Count(&healthaudit.TaskChangeReceipt{})
			require.NoError(t, err)
			assert.Equal(t, int64(1), n)
			raw, err := os.ReadFile(path + ".unavailable")
			require.NoError(t, err)
			assert.Contains(t, string(raw), `"request_id":"`+id+`"`)
			assert.NotContains(t, string(raw), `"outcome":"committed"`)
			assert.NotContains(t, string(raw), "SyntheticCommittedPatchSinkDown")
		})
	}
	t.Run("unqualified v1 and v2 task routes blocked without adapting ordinary mode", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		for _, item := range []struct{ method, route, body string }{
			{http.MethodPost, "/api/v1/tasks/1", `{"title":"SyntheticV1Blocked"}`},
			{http.MethodDelete, "/api/v1/tasks/2", ""},
			{http.MethodPut, "/api/v1/projects/1/tasks", `{"title":"SyntheticV1CreateBlocked"}`},
			{http.MethodPost, "/api/v2/projects/1/tasks/bulk", `[]`},
			{http.MethodPost, "/api/v2/tasks/1/duplicate", `{}`},
		} {
			rec := adminReq(t, e, item.method, item.route, &testuser1, item.body)
			require.Equal(t, http.StatusForbidden, rec.Code, item.route+": "+rec.Body.String())
		}
		db.AssertExists(t, "tasks", map[string]any{"id": 1, "title": "task #1"}, false)
		db.AssertMissing(t, "tasks", map[string]any{"title": "SyntheticV1CreateBlocked"})
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
	})
}

func TestHealthcareProjectDuplicateDenied(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{http.MethodPut, "/api/v1/projects/1/duplicate"},
		{http.MethodPost, "/api/v2/projects/1/duplicate"},
	} {
		t.Run(tc.method, func(t *testing.T) {
			e, path := healthcareAuditFixture(t)
			files.InitTestFileFixtures(t)
			engine, err := db.CreateTestEngine()
			require.NoError(t, err)
			counts := func() []int64 {
				var result []int64
				for _, model := range []any{&models.Project{}, &models.Task{}, &models.TaskAttachment{}, &healthaudit.TaskCreateReceipt{}, &healthaudit.TaskChangeReceipt{}} {
					n, err := engine.Count(model)
					require.NoError(t, err)
					result = append(result, n)
				}
				return result
			}
			before := counts()
			require.Positive(t, before[1])
			events.ClearDispatchedEvents()
			check := func(status int) {
				t.Helper()
				rec := adminReq(t, e, tc.method, tc.path, &testuser1, `{"parent_project_id":0,"duplicate_shares":false}`)
				assert.Equal(t, status, rec.Code)
				assert.Zero(t, rec.Body.Len())
				assert.Equal(t, before, counts())
				assert.Empty(t, events.GetDispatchedEvents((&models.TaskCreatedEvent{}).Name()))
			}
			check(http.StatusForbidden)
			raw, err := os.ReadFile(path)
			require.NoError(t, err)
			lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
			require.Len(t, lines, 2)
			var attempt, decision healthaudit.Event
			require.NoError(t, json.Unmarshal([]byte(lines[0]), &attempt))
			require.NoError(t, json.Unmarshal([]byte(lines[1]), &decision))
			assert.Equal(t, "attempt", attempt.Stage)
			assert.NotEmpty(t, attempt.RequestID)
			assert.Equal(t, attempt.RequestID, decision.RequestID)
			assert.Equal(t, "response_admitted", decision.Stage)
			assert.Equal(t, http.StatusForbidden, decision.Status)
			assert.Nil(t, decision.TaskCreate)
			assert.Nil(t, decision.TaskChange)
			require.NoError(t, os.Remove(path))
			check(http.StatusServiceUnavailable)
		})
	}
}

func TestHealthcareTaskRestoreTransactionalReceipt(t *testing.T) {
	const taskID = int64(51)
	const uri = "/api/v2/tasks/51/restore"
	checkTask := func(t *testing.T, deleted bool) {
		t.Helper()
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		var task models.Task
		found, err := engine.Unscoped().ID(taskID).Get(&task)
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, deleted, !task.DeletedAt.IsZero())
	}
	checkReceipt := func(t *testing.T, rec *httptest.ResponseRecorder, exists bool) string {
		t.Helper()
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		var receipt healthaudit.TaskChangeReceipt
		found, err := engine.ID(id).Get(&receipt)
		require.NoError(t, err)
		require.Equal(t, exists, found)
		if exists {
			assert.Equal(t, testuser1.ID, receipt.ActorID)
			assert.Equal(t, taskID, receipt.TaskID)
			assert.Equal(t, int64(1), receipt.ProjectID)
			assert.Equal(t, "restore", receipt.Operation)
		}
		return id
	}
	t.Run("authorized restore creates same-transaction receipt, retry is not another mutation", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		events.ClearDispatchedEvents()
		checkTask(t, true)
		rec := adminReq(t, e, http.MethodPost, uri, &testuser1, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		id := checkReceipt(t, rec, true)
		checkTask(t, false)
		assert.Len(t, events.GetDispatchedEvents((&models.TaskRestoredEvent{}).Name()), 1)
		retry := adminReq(t, e, http.MethodPost, uri, &testuser1, "")
		require.GreaterOrEqual(t, retry.Code, 400)
		checkReceipt(t, retry, false)
		checkTask(t, false)
		assert.Len(t, events.GetDispatchedEvents((&models.TaskRestoredEvent{}).Name()), 1)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"receipt_request_id":"`+id+`"`)
		assert.Contains(t, string(raw), `"operation":"restore"`)
		assert.Contains(t, string(raw), `"outcome":"committed"`)
		assert.NotContains(t, string(raw), "task #51 soft deleted")
	})
	t.Run("permission denial never restores or claims a receipt", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		events.ClearDispatchedEvents()
		rec := humaRequest(t, e, http.MethodPost, uri, "", humaTokenFor(t, &testuser13), "")
		require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, rec.Code)
		checkReceipt(t, rec, false)
		checkTask(t, true)
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskRestoredEvent{}).Name()))
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
	})
	t.Run("receipt insert failure rolls restore back", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		events.ClearDispatchedEvents()
		require.NoError(t, engine.DropTables(healthaudit.TaskChangeReceipt{}))
		t.Cleanup(func() { require.NoError(t, engine.Sync2(healthaudit.TaskChangeReceipt{})) })
		rec := adminReq(t, e, http.MethodPost, uri, &testuser1, "")
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		checkTask(t, true)
		assert.Empty(t, events.GetDispatchedEvents((&models.TaskRestoredEvent{}).Name()))
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
	})
	t.Run("postcommit ledger outage refuses response with reconciliation ID", func(t *testing.T) {
		// Inject at the actual handler response boundary, inside the audit
		// response writer, exactly as with PATCH/DELETE tests.
		e, path := healthcareAuditFixture(t)
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				if c.Path() == "/api/v2/tasks/:task/restore" && c.Request().Method == http.MethodPost {
					r, err := echo.UnwrapResponse(c.Response())
					require.NoError(t, err)
					r.ResponseWriter = &healthcareSinkRemovalWriter{ResponseWriter: r.ResponseWriter, status: http.StatusOK, remove: func() { require.NoError(t, os.Rename(path, path+".unavailable")) }}
				}
				return next(c)
			}
		})
		rec := adminReq(t, e, http.MethodPost, uri, &testuser1, "")
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Body.String())
		assert.Equal(t, "true", rec.Header().Get("X-ADHdo-Reconcile-Before-Retry"))
		checkReceipt(t, rec, true)
		checkTask(t, false)
		raw, err := os.ReadFile(path + ".unavailable")
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
	})
}

func TestHealthcareProjectSubtreeTrashDenied(t *testing.T) {
	e, path := healthcareAuditFixture(t)
	files.InitTestFileFixtures(t)
	engine, err := db.CreateTestEngine()
	require.NoError(t, err)
	events.ClearDispatchedEvents()
	var beforeProjects []models.Project
	require.NoError(t, engine.Unscoped().Cols("id", "deleted_at").OrderBy("id").Find(&beforeProjects))
	var beforeTasks []models.Task
	require.NoError(t, engine.Unscoped().Cols("id", "project_id", "deleted_at").OrderBy("id").Find(&beforeTasks))
	for _, tc := range []struct{ method, route string }{
		{http.MethodDelete, "/api/v1/projects/1"},
		{http.MethodDelete, "/api/v2/projects/1"},
		{http.MethodPost, "/api/v2/projects/45/restore"},
		{http.MethodDelete, "/api/v2/projects/45/permanent"},
		{http.MethodDelete, "/api/v2/projects/deleted"},
	} {
		rec := adminReq(t, e, tc.method, tc.route, &testuser1, "")
		require.Equal(t, http.StatusForbidden, rec.Code, tc.route+": "+rec.Body.String())
		require.Empty(t, rec.Body.String())
	}
	var afterProjects []models.Project
	require.NoError(t, engine.Unscoped().Cols("id", "deleted_at").OrderBy("id").Find(&afterProjects))
	var afterTasks []models.Task
	require.NoError(t, engine.Unscoped().Cols("id", "project_id", "deleted_at").OrderBy("id").Find(&afterTasks))
	assert.Equal(t, beforeProjects, afterProjects)
	assert.Equal(t, beforeTasks, afterTasks)
	assert.Empty(t, events.GetDispatchedEvents((&models.ProjectDeletedEvent{}).Name()))
	assert.Empty(t, events.GetDispatchedEvents((&models.ProjectPurgedEvent{}).Name()))
	assert.Empty(t, events.GetDispatchedEvents((&models.ProjectRestoredEvent{}).Name()))
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), `"outcome":"committed"`)
	require.NoError(t, os.Remove(path))
	rec := adminReq(t, e, http.MethodDelete, "/api/v2/projects/45/permanent", &testuser1, "")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	db.AssertExists(t, "projects", map[string]any{"id": 45}, false)
	db.AssertExists(t, "projects", map[string]any{"id": 46}, false)
}
