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
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
