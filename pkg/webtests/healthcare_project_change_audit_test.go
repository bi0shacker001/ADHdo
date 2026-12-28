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
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/healthaudit"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web/handler"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

func TestHealthcareProjectChangeReceipts(t *testing.T) {
	create := func(t *testing.T, e *echo.Echo, title string, parent int64) models.Project {
		t.Helper()
		body, err := json.Marshal(map[string]any{"title": title, "parent_project_id": parent})
		require.NoError(t, err)
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1, string(body))
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var p models.Project
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
		require.Positive(t, p.ID)
		require.GreaterOrEqual(t, p.Position, 0.1)
		return p
	}
	route := func(p models.Project) string { return fmt.Sprintf("/api/v2/projects/%d", p.ID) }
	patch := func(t *testing.T, e *echo.Echo, p models.Project, body string) *httptest.ResponseRecorder {
		t.Helper()
		return humaRequest(t, e, http.MethodPatch, route(p), body, humaTokenFor(t, &testuser1), "application/merge-patch+json")
	}
	readReceipt := func(t *testing.T, rec *httptest.ResponseRecorder, p models.Project, op string) string {
		t.Helper()
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		var receipt healthaudit.ProjectChangeReceipt
		found, err := engine.ID(id).Get(&receipt)
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, p.ID, receipt.ProjectID)
		assert.Equal(t, testuser1.ID, receipt.ActorID)
		assert.Equal(t, testuser1.ID, receipt.OwnerID)
		assert.Equal(t, int64(0), receipt.ParentID)
		assert.Equal(t, op, receipt.Operation)
		return id
	}
	t.Run("PUT and PATCH exact persisted project receipts", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		p := create(t, e, "Synthetic project original", 0)
		get := adminReq(t, e, http.MethodGet, route(p), &testuser1, "")
		require.Equal(t, http.StatusOK, get.Code, get.Body.String())
		var body map[string]any
		require.NoError(t, json.Unmarshal(get.Body.Bytes(), &body))
		body["title"] = "Synthetic project PUT private"
		body["description"] = "Synthetic project description private"
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		rec := adminReq(t, e, http.MethodPut, route(p), &testuser1, string(raw))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		putID := readReceipt(t, rec, p, "put")
		rec = patch(t, e, p, `{"title":"Synthetic project PATCH private","is_favorite":true}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		patchID := readReceipt(t, rec, p, "patch")
		assert.NotEqual(t, putID, patchID)
		db.AssertExists(t, "projects", map[string]any{"id": p.ID, "title": "Synthetic project PATCH private"}, false)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		count, err := engine.Where("project_id = ?", p.ID).Count(&healthaudit.ProjectChangeReceipt{})
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
		raw, err = os.ReadFile(path)
		require.NoError(t, err)
		for _, marker := range []string{"Synthetic project PUT private", "Synthetic project PATCH private", "Synthetic project description private"} {
			assert.NotContains(t, string(raw), marker)
		}
		var outer, inner bool
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			var ev healthaudit.Event
			require.NoError(t, json.Unmarshal([]byte(line), &ev))
			if ev.Stage == "response_admitted" && ev.ProjectChange != nil && ev.ProjectChange.ReceiptRequestID == patchID && ev.ProjectChange.Outcome == "committed" {
				assert.Equal(t, p.ID, ev.ProjectChange.ProjectID)
				outer = outer || (ev.Method == http.MethodPatch && ev.RequestID == patchID)
				inner = inner || ev.Method == http.MethodPut
			}
		}
		assert.True(t, outer)
		assert.True(t, inner)
	})
	t.Run("no-op PATCH no receipt", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		p := create(t, e, "Synthetic no-op project", 0)
		rec := patch(t, e, p, `{}`)
		require.Equal(t, http.StatusNotModified, rec.Code, rec.Body.String())
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		db.AssertMissing(t, "healthcare_project_change_receipts", map[string]any{"request_id": id})
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"project_change":{"receipt_request_id":"`+id+`","operation":"patch","outcome":"not_modified"}`)
	})
	t.Run("missing receipt table rolls back update and pending events", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		p := create(t, e, "Synthetic before rollback", 0)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		require.NoError(t, engine.DropTables(healthaudit.ProjectChangeReceipt{}))
		t.Cleanup(func() { require.NoError(t, engine.Sync2(healthaudit.ProjectChangeReceipt{})) })
		events.ClearDispatchedEvents()
		rec := patch(t, e, p, `{"title":"Synthetic forbidden write rollback"}`)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		db.AssertExists(t, "projects", map[string]any{"id": p.ID, "title": p.Title}, false)
		assert.Empty(t, events.GetDispatchedEvents((&models.ProjectUpdatedEvent{}).Name()))
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "Synthetic forbidden write rollback")
	})
	t.Run("forced rollback after receipt insert rolls back both", func(t *testing.T) {
		e, _ := healthcareAuditFixture(t)
		p := create(t, e, "Synthetic old title", 0)
		const id = "fedcba9876543210fedcba9876543222"
		ctx, capture := healthaudit.WithProjectChangeCapture(context.Background(), id, "put", p.ID)
		update := p
		update.Title = "Synthetic after receipt rollback"
		events.ClearDispatchedEvents()
		injected := errors.New("synthetic rollback")
		err := handler.DoUpdateWithBeforeCommit(ctx, &update, &testuser1, func(s *xorm.Session) error {
			require.NoError(t, capture.Record(s, testuser1.ID, p.ID, testuser1.ID, 0))
			return injected
		})
		require.ErrorIs(t, err, injected)
		db.AssertExists(t, "projects", map[string]any{"id": p.ID, "title": p.Title}, false)
		db.AssertMissing(t, "healthcare_project_change_receipts", map[string]any{"request_id": id})
		assert.Empty(t, events.GetDispatchedEvents((&models.ProjectUpdatedEvent{}).Name()))
	})
	t.Run("permission and unqualified cascade or alternate routes denied", func(t *testing.T) {
		e, _ := healthcareAuditFixture(t)
		root := create(t, e, "Synthetic parent", 0)
		child := create(t, e, "Synthetic child", root.ID)
		other := create(t, e, "Synthetic other", 0)
		for _, body := range []string{
			`{"is_archived":true}`,
			fmt.Sprintf(`{"parent_project_id":%d}`, other.ID),
			`{"position":0.01}`,
		} {
			rec := patch(t, e, root, body)
			require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
			require.Len(t, id, 32)
			db.AssertMissing(t, "healthcare_project_change_receipts", map[string]any{"request_id": id})
		}
		rec := humaRequest(t, e, http.MethodPatch, route(root), `{"title":"Synthetic denied outsider"}`, humaTokenFor(t, &testuser2), "application/merge-patch+json")
		require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, rec.Code, rec.Body.String())
		db.AssertMissing(t, "healthcare_project_change_receipts", map[string]any{"request_id": rec.Header().Get("X-ADHdo-Audit-Request-ID")})
		rec = adminReq(t, e, http.MethodPost, fmt.Sprintf("/api/v1/projects/%d", root.ID), &testuser1, `{"title":"Synthetic legacy bypass"}`)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		db.AssertExists(t, "projects", map[string]any{"id": root.ID, "title": root.Title, "is_archived": false, "position": root.Position}, false)
		db.AssertExists(t, "projects", map[string]any{"id": child.ID, "parent_project_id": root.ID, "is_archived": false}, false)
		db.AssertExists(t, "projects", map[string]any{"id": other.ID, "position": other.Position, "is_archived": false}, false)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		count, err := engine.Where("project_id = ?", root.ID).Count(&healthaudit.ProjectChangeReceipt{})
		require.NoError(t, err)
		assert.Zero(t, count)
	})
	t.Run("archived subtree and saved-filter projection stay untouched", func(t *testing.T) {
		e, _ := healthcareAuditFixture(t)
		root := create(t, e, "Synthetic archived parent", 0)
		child := create(t, e, "Synthetic archived child", root.ID)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		// Synthetic pre-existing archived state, not an application mutation.
		_, err = engine.In("id", []int64{root.ID, child.ID}).Cols("is_archived").Update(&models.Project{IsArchived: true})
		require.NoError(t, err)
		rec := patch(t, e, root, `{"is_archived":false}`)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		db.AssertExists(t, "projects", map[string]any{"id": root.ID, "is_archived": true}, false)
		db.AssertExists(t, "projects", map[string]any{"id": child.ID, "is_archived": true}, false)
		db.AssertMissing(t, "healthcare_project_change_receipts", map[string]any{"request_id": rec.Header().Get("X-ADHdo-Audit-Request-ID")})
		rec = adminReq(t, e, http.MethodGet, "/api/v2/projects/-2", &testuser1, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		body["title"] = "Synthetic denied saved-filter projection"
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		rec = adminReq(t, e, http.MethodPut, "/api/v2/projects/-2", &testuser1, string(raw))
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		db.AssertExists(t, "saved_filters", map[string]any{"id": int64(1), "title": "testfilter1"}, false)
		db.AssertMissing(t, "healthcare_project_change_receipts", map[string]any{"request_id": rec.Header().Get("X-ADHdo-Audit-Request-ID")})
	})
	t.Run("postcommit sink failure suppresses response and requires reconciliation", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		p := create(t, e, "Synthetic before audit outage", 0)
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				if c.Request().Method == http.MethodPatch && c.Path() == "/api/v2/projects/:id" {
					r, err := echo.UnwrapResponse(c.Response())
					require.NoError(t, err)
					r.ResponseWriter = &healthcareSinkRemovalWriter{ResponseWriter: r.ResponseWriter, status: http.StatusOK, remove: func() { require.NoError(t, os.Rename(path, path+".unavailable")) }}
				}
				return next(c)
			}
		})
		rec := patch(t, e, p, `{"title":"Synthetic committed project while audit unavailable"}`)
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Body.String())
		assert.Equal(t, "true", rec.Header().Get("X-ADHdo-Reconcile-Before-Retry"))
		readReceipt(t, rec, p, "patch")
		db.AssertExists(t, "projects", map[string]any{"id": p.ID, "title": "Synthetic committed project while audit unavailable"}, false)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		count, err := engine.Where("project_id = ?", p.ID).Count(&healthaudit.ProjectChangeReceipt{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
	})
}
