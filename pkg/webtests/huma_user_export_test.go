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
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/keyvalue"
	"code.vikunja.io/api/pkg/user"

	"code.vikunja.io/api/pkg/files"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHumaUserExport covers the v2 data-export endpoints. Fixture topology
// (pkg/db/fixtures/users.yml + files.yml):
//   - user1:  local, password 12345678, export_file_id 1 (file row exists, no bytes).
//   - user14: non-local (OIDC), no password to confirm.
//   - user15: local, no export.
func TestHumaUserExport(t *testing.T) {
	t.Run("Request with the correct password", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/user/export/request",
			`{"password":"12345678"}`, humaTokenFor(t, &testuser1), "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Contains(t, rec.Body.String(), "requested data export")
	})

	t.Run("Request with a wrong password is refused", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/user/export/request",
			`{"password":"wrong-password"}`, humaTokenFor(t, &testuser1), "")
		require.NotEqual(t, http.StatusOK, rec.Code,
			"a wrong password must not start an export; body: %s", rec.Body.String())
	})

	t.Run("Request and download as a non-local user require fresh authentication", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/user/export/request",
			`{}`, humaTokenFor(t, &testuser14), "")
		require.Equal(t, http.StatusForbidden, rec.Code, "body: %s", rec.Body.String())
		rec = humaRequest(t, e, http.MethodPost, "/api/v2/user/export/download", `{}`, humaTokenFor(t, &testuser14), "")
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	})

	t.Run("Download streams the export bytes", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		freshExportFixture(t)
		// user1's export points at file 1; setupTestEnv resets storage, so write
		// real bytes for it (size matches the fixture's declared 100 bytes).
		content := bytes.Repeat([]byte("v"), 100)
		require.NoError(t, (&files.File{ID: 1, Size: uint64(len(content))}).Save(bytes.NewReader(content)))

		rec := humaRequest(t, e, http.MethodPost, "/api/v2/user/export/download",
			`{"password":"12345678"}`, humaTokenFor(t, &testuser1), "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, content, rec.Body.Bytes(), "the streamed export bytes must match")
		assert.Contains(t, rec.Header().Get("Content-Disposition"), "test")
		assert.Equal(t, "no-store, private", rec.Header().Get("Cache-Control"), "downloads must never be cached")
	})

	t.Run("Download with a wrong password is refused", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/user/export/download",
			`{"password":"wrong-password"}`, humaTokenFor(t, &testuser1), "")
		require.NotEqual(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	})

	t.Run("Download without an export returns 404", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/user/export/download",
			`{"password":"12345678"}`, humaTokenFor(t, &testuser15), "")
		assert.Equal(t, http.StatusNotFound, rec.Code, "body: %s", rec.Body.String())
	})

	t.Run("Download with a missing physical file returns 404", func(t *testing.T) {
		// user1 has export_file_id 1, but setupTestEnv leaves its bytes unwritten.
		e, err := setupTestEnv()
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/user/export/download",
			`{"password":"12345678"}`, humaTokenFor(t, &testuser1), "")
		assert.Equal(t, http.StatusNotFound, rec.Code, "body: %s", rec.Body.String())
	})

	t.Run("Status returns the export metadata", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		freshExportFixture(t)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/user/export", "", humaTokenFor(t, &testuser1), "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"id":1`)
		assert.Contains(t, rec.Body.String(), `"expires"`)
	})

	t.Run("Status without an export returns null", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/user/export", "", humaTokenFor(t, &testuser15), "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.JSONEq(t, "null", rec.Body.String())
	})

	t.Run("Unauthenticated request is rejected", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/user/export", "", "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "body: %s", rec.Body.String())
	})

	t.Run("Download is documented as a 200 response", func(t *testing.T) {
		e, err := setupTestEnv()
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/api/v2/openapi.json", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var spec map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &spec))

		paths, _ := spec["paths"].(map[string]any)
		path, _ := paths["/user/export/download"].(map[string]any)
		post, ok := path["post"].(map[string]any)
		require.True(t, ok, "POST /user/export/download must be in the spec")
		responses, _ := post["responses"].(map[string]any)
		assert.Contains(t, responses, "200")
		assert.NotContains(t, responses, "201")
	})
}

func freshExportFixture(t *testing.T) {
	t.Helper()
	s := db.NewSession()
	defer s.Close()
	_, err := s.ID(1).Cols("created").Update(&files.File{Created: time.Now()})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
}

// Actual HTTP v1/v2 routes, local account fixture 10 with TOTP enabled. Verify
// no queued export or archive bytes on a rejected factor, and no replay.
func TestExportStepUp(t *testing.T) {
	for _, version := range []string{"v1", "v2"} {
		for _, operation := range []string{"request", "download"} {
			t.Run(version+"/"+operation, func(t *testing.T) {
				e, err := setupTestEnv()
				require.NoError(t, err)
				token := humaTokenFor(t, &testuser10)
				route := "/api/" + version + "/user/export/" + operation
				content := bytes.Repeat([]byte("S"), 100)
				if operation == "download" {
					freshExportFixture(t)
					s := db.NewSession()
					defer s.Close()
					_, err := s.ID(testuser10.ID).Cols("export_file_id").Update(&user.User{ExportFileID: 1})
					require.NoError(t, err)
					require.NoError(t, s.Commit())
					require.NoError(t, (&files.File{ID: 1, Size: uint64(len(content))}).Save(bytes.NewReader(content)))
				}
				events.ClearDispatchedEvents()
				fail := humaRequest(t, e, http.MethodPost, route, `{"password":"12345678"}`, token, "")
				require.Equal(t, http.StatusPreconditionFailed, fail.Code, fail.Body.String())
				_, counted, err := keyvalue.Get(testuser10.GetFailedTOTPAttemptsKey())
				require.NoError(t, err)
				assert.False(t, counted, "prompting for a missing code is not a guessed code")
				code, err := totp.GenerateCode("JBSWY3DPEHPK3PXP", time.Now())
				require.NoError(t, err)
				wrong := "000000"
				if code == wrong {
					wrong = "123456"
				}
				fail = humaRequest(t, e, http.MethodPost, route, fmt.Sprintf(`{"password":"12345678","totp_passcode":%q}`, wrong), token, "")
				require.Equal(t, http.StatusPreconditionFailed, fail.Code, fail.Body.String())
				attempts, counted, err := keyvalue.Get(testuser10.GetFailedTOTPAttemptsKey())
				require.NoError(t, err)
				assert.True(t, counted)
				assert.Equal(t, int64(1), attempts)
				assert.NotContains(t, fail.Body.String(), string(content))
				assert.Empty(t, events.GetDispatchedEvents((&models.UserDataExportRequestedEvent{}).Name()))
				body := fmt.Sprintf(`{"password":"12345678","totp_passcode":%q}`, code)
				ok := humaRequest(t, e, http.MethodPost, route, body, token, "")
				require.Equal(t, http.StatusOK, ok.Code, ok.Body.String())
				if operation == "download" {
					assert.Equal(t, content, ok.Body.Bytes())
					assert.Equal(t, "no-store, private", ok.Header().Get("Cache-Control"))
				} else {
					assert.Len(t, events.GetDispatchedEvents((&models.UserDataExportRequestedEvent{}).Name()), 1)
				}
				replay := humaRequest(t, e, http.MethodPost, route, body, token, "")
				assert.NotEqual(t, http.StatusOK, replay.Code)
				assert.NotContains(t, replay.Body.String(), string(content))
				if operation == "request" {
					assert.Len(t, events.GetDispatchedEvents((&models.UserDataExportRequestedEvent{}).Name()), 1)
				}
			})
		}
	}
}

func TestHealthcareExportRemainsBlocked(t *testing.T) {
	e, path := healthcareAuditFixture(t)
	events.ClearDispatchedEvents()
	const secretMarker = "synthetic-password-do-not-record"
	for _, version := range []string{"v1", "v2"} {
		for _, operation := range []string{"request", "download"} {
			rec := adminReq(t, e, http.MethodPost, "/api/"+version+"/user/export/"+operation, &testuser1,
				`{"password":"synthetic-password-do-not-record","totp_passcode":"876543"}`)
			require.Equal(t, http.StatusForbidden, rec.Code)
			assert.Empty(t, rec.Body.String())
		}
		rec := adminReq(t, e, http.MethodGet, "/api/"+version+"/user/export", &testuser1, "")
		require.Equal(t, http.StatusForbidden, rec.Code)
	}
	assert.Empty(t, events.GetDispatchedEvents((&models.UserDataExportRequestedEvent{}).Name()))
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), secretMarker)
	assert.NotContains(t, string(raw), "876543")
	assert.Contains(t, string(raw), `"route":"/api/v2/user/export/download"`)
	assert.Contains(t, string(raw), `"status":403`)
}

func TestExportDelegatedTokenDenied(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	// Existing synthetic API token fixture #1, a valid delegated credential
	// for user1. Export routes are not in its allowed operation table.
	const token = "tk_2eef46f40ebab3304919ab2e7e39993f75f29d2e"
	events.ClearDispatchedEvents()
	for _, version := range []string{"v1", "v2"} {
		base := "/api/" + version + "/user/export"
		for _, operation := range []string{"/request", "/download"} {
			rec := humaRequest(t, e, http.MethodPost, base+operation, `{"password":"12345678"}`, token, "")
			require.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, rec.Code)
		}
		rec := humaRequest(t, e, http.MethodGet, base, "", token, "")
		require.Contains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, rec.Code)
	}
	assert.Empty(t, events.GetDispatchedEvents((&models.UserDataExportRequestedEvent{}).Name()))
}
