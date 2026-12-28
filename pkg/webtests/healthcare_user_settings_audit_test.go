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
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/healthaudit"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthcareSelfSettingsReceipts(t *testing.T) {
	const route = "/api/v2/user/settings/general"
	const legacy = "/api/v1/user/settings/general"
	const first = "SyntheticProfilePUTNeverLog"
	const second = "SyntheticProfilePATCHNeverLog"
	const old = "SyntheticProfileLegacyNeverLog"
	patch := func(t *testing.T, e *echo.Echo, u *user.User, body string) *httptest.ResponseRecorder {
		t.Helper()
		return humaRequest(t, e, http.MethodPatch, route, body, humaTokenFor(t, u), "application/merge-patch+json")
	}
	readReceipt := func(t *testing.T, rec *httptest.ResponseRecorder, actor int64, op string) string {
		t.Helper()
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		var receipt healthaudit.UserSettingsReceipt
		found, err := engine.ID(id).Get(&receipt)
		require.NoError(t, err)
		require.True(t, found)
		assert.Equal(t, actor, receipt.ActorID)
		assert.Equal(t, op, receipt.Operation)
		assert.False(t, receipt.RecordedAt.IsZero())
		return id
	}
	t.Run("both real APIs and PATCH commit only own metadata", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		rec := adminReq(t, e, http.MethodPut, route, &testuser1, `{"overdue_tasks_reminders_time":"09:00","frontend_settings":{"task_support":{"marker":"`+first+`"}}}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		putID := readReceipt(t, rec, testuser1.ID, "put")
		rec = patch(t, e, &testuser1, `{"frontend_settings":{"task_support":{"marker":"`+second+`"}}}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		patchID := readReceipt(t, rec, testuser1.ID, "patch")
		assert.NotEqual(t, putID, patchID)
		rec = adminReq(t, e, http.MethodPost, legacy, &testuser1, `{"overdue_tasks_reminders_time":"09:00","frontend_settings":{"task_support":{"marker":"`+old+`"}}}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		legacyID := readReceipt(t, rec, testuser1.ID, "post")
		assert.NotEqual(t, patchID, legacyID)
		own := adminReq(t, e, http.MethodGet, route, &testuser1, "")
		require.Equal(t, http.StatusOK, own.Code)
		assert.Contains(t, own.Body.String(), old)
		other := adminReq(t, e, http.MethodGet, route, &testuser2, "")
		require.Equal(t, http.StatusOK, other.Code)
		assert.NotContains(t, other.Body.String(), old)
		rec = patch(t, e, &testuser2, `{"frontend_settings":{"task_support":{"marker":"SyntheticOtherUserNeverLog"}}}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		readReceipt(t, rec, testuser2.ID, "patch")
		own = adminReq(t, e, http.MethodGet, route, &testuser1, "")
		assert.Contains(t, own.Body.String(), old)
		assert.NotContains(t, own.Body.String(), "SyntheticOtherUserNeverLog")
		rec = patch(t, e, &testuser1, `{"frontend_settings":{"task_support":null}}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		readReceipt(t, rec, testuser1.ID, "patch")
		own = adminReq(t, e, http.MethodGet, route, &testuser1, "")
		require.Equal(t, http.StatusOK, own.Code)
		assert.NotContains(t, own.Body.String(), old)
		other = adminReq(t, e, http.MethodGet, route, &testuser2, "")
		require.Equal(t, http.StatusOK, other.Code)
		assert.Contains(t, other.Body.String(), "SyntheticOtherUserNeverLog")
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		for _, marker := range []string{first, second, old, "SyntheticOtherUserNeverLog", "task_support", "frontend_settings"} {
			assert.NotContains(t, string(raw), marker)
		}
		var outer, inner bool
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			var ev healthaudit.Event
			require.NoError(t, json.Unmarshal([]byte(line), &ev))
			if ev.Stage == "response_admitted" && ev.UserSettings != nil && ev.UserSettings.ReceiptRequestID == patchID && ev.UserSettings.Outcome == "committed" {
				assert.Equal(t, testuser1.ID, ev.UserSettings.ActorID)
				outer = outer || (ev.Method == http.MethodPatch && ev.RequestID == patchID)
				inner = inner || ev.Method == http.MethodPut
			}
		}
		assert.True(t, outer)
		assert.True(t, inner)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		count, err := engine.Count(&healthaudit.UserSettingsReceipt{})
		require.NoError(t, err)
		assert.Equal(t, int64(5), count)
	})
	t.Run("no-op PATCH and unauthenticated request have no receipt", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		rec := patch(t, e, &testuser1, `{}`)
		require.Equal(t, http.StatusNotModified, rec.Code, rec.Body.String())
		id := rec.Header().Get("X-ADHdo-Audit-Request-ID")
		require.Len(t, id, 32)
		db.AssertMissing(t, "healthcare_user_settings_receipts", map[string]any{"request_id": id})
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(raw), `"user_settings":{"receipt_request_id":"`+id+`","operation":"patch","outcome":"not_modified"}`)
		rec = humaRequest(t, e, http.MethodPut, route, `{"overdue_tasks_reminders_time":"09:00"}`, "", "")
		require.Equal(t, http.StatusUnauthorized, rec.Code)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		count, err := engine.Count(&healthaudit.UserSettingsReceipt{})
		require.NoError(t, err)
		assert.Zero(t, count)
	})
	t.Run("missing receipt table rolls back both API settings writes", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		require.NoError(t, engine.DropTables(healthaudit.UserSettingsReceipt{}))
		t.Cleanup(func() { require.NoError(t, engine.Sync2(healthaudit.UserSettingsReceipt{})) })
		before := adminReq(t, e, http.MethodGet, route, &testuser1, "")
		require.Equal(t, http.StatusOK, before.Code)
		rec := patch(t, e, &testuser1, `{"frontend_settings":{"task_support":{"marker":"SyntheticRollbackNeverLog"}}}`)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		rec = adminReq(t, e, http.MethodPost, legacy, &testuser1, `{"overdue_tasks_reminders_time":"09:00","frontend_settings":{"task_support":{"marker":"SyntheticLegacyRollbackNeverLog"}}}`)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		after := adminReq(t, e, http.MethodGet, route, &testuser1, "")
		require.Equal(t, http.StatusOK, after.Code)
		assert.JSONEq(t, before.Body.String(), after.Body.String())
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "SyntheticRollbackNeverLog")
		assert.NotContains(t, string(raw), "SyntheticLegacyRollbackNeverLog")
	})
	t.Run("forced rollback after insert rolls back receipt and self settings", func(t *testing.T) {
		e, _ := healthcareAuditFixture(t)
		before := adminReq(t, e, http.MethodGet, route, &testuser1, "")
		require.Equal(t, http.StatusOK, before.Code)
		const id = "abcdefabcdefabcdefabcdefabcdefab"
		_, capture := healthaudit.WithUserSettingsCapture(context.Background(), id, "put")
		s := db.NewSession()
		defer s.Close()
		u, err := user.GetUserWithEmail(s, &user.User{ID: testuser1.ID})
		require.NoError(t, err)
		settings := models.NewUserGeneralSettings(u)
		settings.FrontendSettings = map[string]any{"task_support": "SyntheticAfterReceiptRollback"}
		require.NoError(t, models.UpdateUserGeneralSettings(s, u, settings))
		require.NoError(t, capture.Record(s, u.ID))
		require.NoError(t, s.Rollback())
		db.AssertMissing(t, "healthcare_user_settings_receipts", map[string]any{"request_id": id})
		after := adminReq(t, e, http.MethodGet, route, &testuser1, "")
		require.Equal(t, http.StatusOK, after.Code)
		assert.JSONEq(t, before.Body.String(), after.Body.String())
	})
	t.Run("postcommit outage suppresses response and preserves receipt", func(t *testing.T) {
		e, path := healthcareAuditFixture(t)
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				if c.Request().Method == http.MethodPatch && c.Path() == route {
					r, err := echo.UnwrapResponse(c.Response())
					require.NoError(t, err)
					r.ResponseWriter = &healthcareSinkRemovalWriter{ResponseWriter: r.ResponseWriter, status: http.StatusOK, remove: func() { require.NoError(t, os.Rename(path, path+".unavailable")) }}
				}
				return next(c)
			}
		})
		rec := patch(t, e, &testuser1, `{"frontend_settings":{"task_support":{"marker":"SyntheticCommittedSettingsNeverLog"}}}`)
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Body.String())
		assert.Equal(t, "true", rec.Header().Get("X-ADHdo-Reconcile-Before-Retry"))
		readReceipt(t, rec, testuser1.ID, "patch")
		s := db.NewSession()
		defer s.Close()
		u, err := user.GetUserWithEmail(s, &user.User{ID: testuser1.ID})
		require.NoError(t, err)
		raw, err := json.Marshal(u.FrontendSettings)
		require.NoError(t, err)
		assert.Contains(t, string(raw), "SyntheticCommittedSettingsNeverLog")
		require.NoError(t, s.Rollback())
		raw, err = os.ReadFile(path + ".unavailable")
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "SyntheticCommittedSettingsNeverLog")
	})
	t.Run("ordinary mode unchanged", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		rec := patch(t, e, &testuser1, `{"frontend_settings":{"task_support":"SyntheticOrdinary"}}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Header().Get("X-ADHdo-Audit-Request-ID"))
		rec = adminReq(t, e, http.MethodPost, legacy, &testuser1, `{"overdue_tasks_reminders_time":"09:00","frontend_settings":{"task_support":"SyntheticOrdinaryLegacy"}}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		engine, err := db.CreateTestEngine()
		require.NoError(t, err)
		count, err := engine.Count(&healthaudit.UserSettingsReceipt{})
		require.NoError(t, err)
		assert.Zero(t, count)
	})
}
