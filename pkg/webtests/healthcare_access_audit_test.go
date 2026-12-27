package webtests

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/healthaudit"
	"code.vikunja.io/api/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthcareAccessAuditReadDenialAndUnavailableSink(t *testing.T) {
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
