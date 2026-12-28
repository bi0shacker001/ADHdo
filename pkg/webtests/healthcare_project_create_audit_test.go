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
	"os"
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

func TestHealthcareProjectCreateTransactionalReceipt(t *testing.T) {
	t.Run("committed project and matching receipt", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		const marker = "SyntheticPrivateProjectReceipt"
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1,
			`{"title":"SyntheticPrivateProjectReceipt","description":"SyntheticPrivateDescription","area_visibility":"private"}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		var project models.Project
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &project))
		require.Positive(t, project.ID)
		db.AssertExists(t, "projects", map[string]any{"id": project.ID, "title": marker}, false)
		db.AssertExists(t, "healthcare_project_create_receipts", map[string]any{
			"request_id": id, "actor_id": testuser1.ID, "project_id": project.ID, "owner_id": testuser1.ID, "parent_id": 0,
		}, false)
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), marker)
		assert.NotContains(t, string(raw), "SyntheticPrivateDescription")
		assert.Contains(t, string(raw), `"project_create":{"outcome":"committed","project_id":`)
		assert.Contains(t, string(raw), `"request_id":"`+id+`"`)
	})
	t.Run("receipt loss rolls back project and events", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		require.NoError(t, engine.DropTables(healthaudit.ProjectCreateReceipt{}))
		t.Cleanup(func() { require.NoError(t, engine.Sync2(healthaudit.ProjectCreateReceipt{})) })
		events.ClearDispatchedEvents()
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1, `{"title":"SyntheticProjectMustRollBack"}`)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		db.AssertMissing(t, "projects", map[string]any{"title": "SyntheticProjectMustRollBack"})
		assert.Empty(t, events.GetDispatchedEvents((&models.ProjectCreatedEvent{}).Name()))
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "SyntheticProjectMustRollBack")
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
		assert.Contains(t, string(raw), `"outcome":"not_confirmed"`)
	})
	t.Run("rollback after staged receipt removes project dependent rows and receipt", func(t *testing.T) {
		_, _ = healthcareAuditFixture(t)
		const id = "fedcba9876543210fedcba9876543211"
		ctx, capture := healthaudit.WithProjectCreateCapture(context.Background(), id)
		p := &models.Project{Title: "SyntheticProjectAfterReceipt"}
		events.ClearDispatchedEvents()
		injected := errors.New("synthetic failure after receipt")
		err := handler.DoCreateWithBeforeCommit(ctx, p, &testuser1, func(s *xorm.Session) error {
			require.NotNil(t, p.ParentProjectID)
			require.NoError(t, capture.Record(s, testuser1.ID, p.ID, p.OwnerID, *p.ParentProjectID))
			return injected
		})
		require.ErrorIs(t, err, injected)
		require.Positive(t, p.ID)
		db.AssertMissing(t, "projects", map[string]any{"id": p.ID})
		db.AssertMissing(t, "project_task_counters", map[string]any{"project_id": p.ID})
		db.AssertMissing(t, "project_ancestors", map[string]any{"project_id": p.ID})
		db.AssertMissing(t, "project_views", map[string]any{"project_id": p.ID})
		db.AssertMissing(t, "healthcare_project_create_receipts", map[string]any{"request_id": id})
		assert.Empty(t, events.GetDispatchedEvents((&models.ProjectCreatedEvent{}).Name()))
		assert.Equal(t, "not_confirmed", capture.Decision().Outcome)
	})
	t.Run("permission denied and unaudited legacy create refused", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1, `{"title":"SyntheticForbiddenParent","parent_project_id":2}`)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		db.AssertMissing(t, "healthcare_project_create_receipts", map[string]any{"request_id": id})
		db.AssertMissing(t, "projects", map[string]any{"title": "SyntheticForbiddenParent"})
		rec = adminReq(t, e, http.MethodPut, "/api/v1/projects", &testuser1, `{"title":"SyntheticUnauditedLegacyProject"}`)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		db.AssertMissing(t, "projects", map[string]any{"title": "SyntheticUnauditedLegacyProject"})
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), `"outcome":"committed"`)
		assert.NotContains(t, string(raw), "SyntheticForbiddenParent")
		assert.NotContains(t, string(raw), "SyntheticUnauditedLegacyProject")
	})
	t.Run("postcommit audit outage requires reconciliation no duplicate", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		const marker = "SyntheticProjectCommittedWhileSinkUnavailable"
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				if c.Request().Method == http.MethodPost && c.Path() == "/api/v2/projects" {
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
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1, `{"title":"SyntheticProjectCommittedWhileSinkUnavailable"}`)
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Body.String())
		assert.Equal(t, "true", rec.Header().Get("X-ADHdo-Reconcile-Before-Retry"))
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		var receipt healthaudit.ProjectCreateReceipt
		found, err := engine.ID(id).Get(&receipt)
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, testuser1.ID, receipt.ActorID)
		db.AssertExists(t, "projects", map[string]any{"id": receipt.ProjectID, "title": marker}, false)
		count, err := engine.Where("title = ?", marker).Count(&models.Project{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		raw, err := os.ReadFile(path + ".unavailable")
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"request_id":"`+id+`"`)
		assert.NotContains(t, string(raw), marker)
		assert.NotContains(t, string(raw), "response_admitted")
	})
}
