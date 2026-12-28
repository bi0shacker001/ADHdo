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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/migration"
	migrationHandler "code.vikunja.io/api/pkg/modules/migration/handler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type importReadCounter struct {
	reader io.Reader
	reads  int
}

func (r *importReadCounter) Read(p []byte) (int, error) {
	r.reads++
	return r.reader.Read(p)
}

func TestHealthcareImportRoutesFailClosed(t *testing.T) {
	for _, key := range []config.Key{config.MigrationTodoistEnable, config.MigrationTrelloEnable, config.MigrationMicrosoftTodoEnable, config.OutgoingRequestsAllowNonRoutableIPs} {
		old := key.Get()
		key.Set(true)
		t.Cleanup(func() { key.Set(old) })
	}
	e, path := healthcareAuditFixture(t)
	engine, err := db.CreateTestEngine()
	require.NoError(t, err)
	require.NoError(t, engine.Sync2(&migration.Status{}))
	_, err = engine.Where("1 = 1").Delete(&migration.Status{})
	require.NoError(t, err)
	// Previously existing synthetic migration statuses; no live claims/uploads.
	owner := &migration.Status{UserID: testuser1.ID, MigratorName: "csv", StartedAt: time.Now().Add(-time.Hour), FinishedAt: time.Now(), ErrorKind: migration.ErrorKindDetail, ErrorMessage: "SyntheticOwnerStatus"}
	outsider := &migration.Status{UserID: testuser2.ID, MigratorName: "csv", StartedAt: time.Now().Add(-time.Hour), FinishedAt: time.Now(), ErrorKind: migration.ErrorKindDetail, ErrorMessage: "SyntheticOtherStatus"}
	_, err = engine.Insert(owner, outsider)
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(http.StatusUnauthorized) }))
	defer srv.Close()
	tables := []any{&migration.Status{}, &models.Project{}, &models.Task{}, &files.File{}, &models.TaskAttachment{}}
	before := make([]int64, len(tables))
	for i, m := range tables {
		before[i], err = engine.Count(m)
		require.NoError(t, err)
	}
	events.ClearDispatchedEvents()
	for _, api := range []string{"/api/v1", "/api/v2"} {
		for _, suffix := range []string{"csv/detect", "csv/preview", "csv/migrate", "vikunja-file/migrate", "ticktick/migrate", "wekan/migrate"} {
			t.Run(api+"/"+suffix, func(t *testing.T) {
				body, typ := multipartImportBody(t, "fixture.csv", []byte("Title\nSyntheticImportNeverParsed\n"), map[string]string{"config": csvTestConfig})
				reader := &importReadCounter{reader: body}
				method := http.MethodPost
				if api == "/api/v1" {
					method = http.MethodPut
				}
				req := httptest.NewRequest(method, api+"/migration/"+suffix, reader)
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", typ)
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)
				require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
				assert.Zero(t, reader.reads, "healthcare gate must precede reading import payload")
				assert.Empty(t, rec.Body.String())
			})
		}
		for _, m := range []string{"todoist", "trello", "microsoft-todo"} {
			t.Run(api+"/"+m, func(t *testing.T) {
				rec := humaRequest(t, e, http.MethodGet, api+"/migration/"+m+"/auth", "", token, "")
				require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
				rec = humaRequest(t, e, http.MethodPost, api+"/migration/"+m+"/migrate", `{"code":"SyntheticImportCodeNeverExpose","state":"SyntheticStateNeverExpose"}`, token, "")
				require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			})
		}
		rec := humaRequest(t, e, http.MethodGet, api+"/migration/csv/status", "", token, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "SyntheticOwnerStatus")
		assert.NotContains(t, rec.Body.String(), "SyntheticOtherStatus")
		rec = humaRequest(t, e, http.MethodGet, api+"/info", "", "", "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var info struct {
			Available []string `json:"available_migrators"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &info))
		assert.NotNil(t, info.Available)
		assert.Empty(t, info.Available)
	}
	for _, m := range []string{"planka", "kaneo"} {
		body, err := json.Marshal(map[string]string{"url": srv.URL, "token": "SyntheticImportTokenNeverExpose"})
		require.NoError(t, err)
		reader := &importReadCounter{reader: bytes.NewReader(body)}
		req := httptest.NewRequest(http.MethodPost, "/api/v2/migration/"+m+"/migrate", reader)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		assert.Zero(t, reader.reads)
	}
	assert.Zero(t, calls.Load(), "no credential verification/provider request")
	assert.Empty(t, events.GetDispatchedEvents((&migrationHandler.FileMigrationRequestedEvent{}).Name()))
	assert.Empty(t, events.GetDispatchedEvents((&migrationHandler.MigrationRequestedEvent{}).Name()))
	for i, m := range tables {
		after, err := engine.Count(m)
		require.NoError(t, err)
		assert.Equal(t, before[i], after)
	}
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	for _, marker := range []string{"SyntheticImportNeverParsed", "SyntheticImportCodeNeverExpose", "SyntheticStateNeverExpose", "SyntheticImportTokenNeverExpose", "SyntheticOwnerStatus", "SyntheticOtherStatus", srv.URL} {
		assert.NotContains(t, string(raw), marker)
	}
	assert.Contains(t, string(raw), `"status":403`)
}
