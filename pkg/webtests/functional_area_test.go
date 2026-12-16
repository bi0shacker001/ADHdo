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
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFunctionalAreaPrivacy(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)

	household := adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1,
		`{"title":"Household","area_visibility":"project"}`)
	require.Equal(t, http.StatusCreated, household.Code, household.Body.String())
	var shared models.Project
	require.NoError(t, json.Unmarshal(household.Body.Bytes(), &shared))
	sharedPath := "/api/v2/projects/" + strconv.FormatInt(shared.ID, 10)

	res := adminReq(t, e, http.MethodPost, sharedPath+"/users", &testuser1,
		`{"username":"user2","permission":1}`)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
	res = adminReq(t, e, http.MethodPost, sharedPath+"/tasks", &testuser2,
		`{"title":"Clean the kitchen","task_type":"household_chore"}`)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())

	res = adminReq(t, e, http.MethodPost, sharedPath+"/tasks", &testuser1,
		`{"title":"Must not appear in Household","task_type":"self_care"}`)
	require.Equal(t, http.StatusUnprocessableEntity, res.Code, res.Body.String())

	private := adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1,
		`{"title":"Private routines","area_visibility":"private"}`)
	require.Equal(t, http.StatusCreated, private.Code, private.Body.String())
	var area models.Project
	require.NoError(t, json.Unmarshal(private.Body.Bytes(), &area))
	require.Equal(t, models.AreaVisibilityPrivate, area.AreaVisibility)
	privatePath := "/api/v2/projects/" + strconv.FormatInt(area.ID, 10)

	const privateTitle = "Private appointment unique marker"
	res = adminReq(t, e, http.MethodPost, privatePath+"/tasks", &testuser1,
		`{"title":"`+privateTitle+`","task_type":"self_care"}`)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
	var task models.Task
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &task))
	require.Equal(t, models.TaskTypeSelfCare, task.TaskType)
	taskPath := "/api/v2/tasks/" + strconv.FormatInt(task.ID, 10)

	res = adminReq(t, e, http.MethodGet, taskPath, &testuser1, "")
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), privateTitle)

	res = adminReq(t, e, http.MethodPost, "/api/v1/tasks/"+strconv.FormatInt(task.ID, 10), &testuser1,
		`{"title":"`+privateTitle+`"}`)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), `"task_type":"self_care"`)

	for _, share := range []struct {
		suffix string
		body   string
	}{
		{"/users", `{"username":"user2","permission":1}`},
		{"/teams", `{"team_id":1,"permission":1}`},
		{"/shares", `{"permission":0}`},
	} {
		res = adminReq(t, e, http.MethodPost, privatePath+share.suffix, &testuser1, share.body)
		assert.Equal(t, http.StatusForbidden, res.Code, res.Body.String())
	}

	res = adminReq(t, e, http.MethodPut, privatePath, &testuser1,
		`{"title":"Private routines","parent_project_id":`+strconv.FormatInt(shared.ID, 10)+`}`)
	assert.Equal(t, http.StatusUnprocessableEntity, res.Code, res.Body.String())
	res = adminReq(t, e, http.MethodPut, taskPath, &testuser1,
		`{"title":"`+privateTitle+`","project_id":`+strconv.FormatInt(shared.ID, 10)+`}`)
	assert.Equal(t, http.StatusUnprocessableEntity, res.Code, res.Body.String())

	for _, path := range []string{privatePath, privatePath + "/tasks", taskPath, "/api/v1/tasks/" + strconv.FormatInt(task.ID, 10)} {
		res = adminReq(t, e, http.MethodGet, path, &testuser2, "")
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, res.Code, path+" "+res.Body.String())
		assert.NotContains(t, res.Body.String(), privateTitle)
		assert.NotContains(t, res.Body.String(), area.Title)
	}

	res = adminReq(t, e, http.MethodGet, "/api/v2/projects", &testuser2, "")
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	assert.Contains(t, res.Body.String(), shared.Title)
	assert.NotContains(t, res.Body.String(), area.Title)

	res = adminReq(t, e, http.MethodGet, sharedPath+"/tasks", &testuser2, "")
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	assert.Contains(t, res.Body.String(), "Clean the kitchen")

	byType := "/api/v2/tasks?filter=" + url.QueryEscape("task_type = self_care")
	res = adminReq(t, e, http.MethodGet, byType, &testuser1, "")
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	assert.Contains(t, res.Body.String(), privateTitle)

	for _, path := range []string{
		"/api/v2/tasks",
		"/api/v2/tasks?q=" + url.QueryEscape(privateTitle),
		byType,
		"/api/v2/tasks?filter=" + url.QueryEscape("project_id = "+strconv.FormatInt(area.ID, 10)),
	} {
		res = adminReq(t, e, http.MethodGet, path, &testuser2, "")
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		assert.NotContains(t, res.Body.String(), privateTitle)
		assert.NotContains(t, res.Body.String(), `"task_type":"self_care"`)
	}
}

func TestSelfCareSectionIsScopedToSignedInAccount(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)

	shared := adminReq(t, e, http.MethodPost, "/api/v2/projects", &testuser1,
		`{"title":"Shared responsibilities","area_visibility":"project"}`)
	require.Equal(t, http.StatusCreated, shared.Code, shared.Body.String())
	var project models.Project
	require.NoError(t, json.Unmarshal(shared.Body.Bytes(), &project))
	path := "/api/v2/projects/" + strconv.FormatInt(project.ID, 10)
	grant := adminReq(t, e, http.MethodPost, path+"/users", &testuser1,
		`{"username":"user2","permission":1}`)
	require.Equal(t, http.StatusCreated, grant.Code, grant.Body.String())
	chore := adminReq(t, e, http.MethodPost, path+"/tasks", &testuser2,
		`{"title":"Shared routine","task_type":"household_chore"}`)
	require.Equal(t, http.StatusCreated, chore.Code, chore.Body.String())

	accounts := []*user.User{&testuser1, &testuser2}
	titles := []string{"First account private routine", "Second account private routine"}
	for i, account := range accounts {
		rec := adminReq(t, e, http.MethodPost, "/api/v2/projects", account,
			`{"title":"Internal test storage","area_visibility":"private"}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var private models.Project
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &private))
		body, err := json.Marshal(map[string]string{"title": titles[i], "task_type": "self_care"})
		require.NoError(t, err)
		rec = adminReq(t, e, http.MethodPost, "/api/v2/projects/"+strconv.FormatInt(private.ID, 10)+"/tasks", account, string(body))
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	}

	section := "/api/v2/tasks?filter=" + url.QueryEscape("task_type = self_care && done = false")
	for i, account := range accounts {
		result := adminReq(t, e, http.MethodGet, section, account, "")
		require.Equal(t, http.StatusOK, result.Code, result.Body.String())
		var page struct {
			Items []models.Task `json:"items"`
			Total int           `json:"total"`
		}
		require.NoError(t, json.Unmarshal(result.Body.Bytes(), &page))
		require.Equal(t, 1, page.Total)
		require.Len(t, page.Items, 1)
		assert.Equal(t, titles[i], page.Items[0].Title)

		search := adminReq(t, e, http.MethodGet, section+"&q="+url.QueryEscape(titles[1-i]), account, "")
		require.Equal(t, http.StatusOK, search.Code, search.Body.String())
		require.NoError(t, json.Unmarshal(search.Body.Bytes(), &page))
		// Full-text search may still match the account's own routine on shared words,
		// so only the other account's routine has to stay out.
		for _, item := range page.Items {
			assert.NotEqual(t, titles[1-i], item.Title)
		}

		visible := adminReq(t, e, http.MethodGet, path+"/tasks", account, "")
		require.Equal(t, http.StatusOK, visible.Code, visible.Body.String())
		assert.Contains(t, visible.Body.String(), "Shared routine")
		assert.NotContains(t, visible.Body.String(), titles[1-i])
	}
}

func TestSelfCareTaskCreationUsesOnlyOwnedStorage(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	const path = "/api/v2/self-care/tasks"
	const badWindow = `{"title":"Invalid routine","start_date":"2026-12-04T17:00:00Z","end_date":"2026-12-04T16:00:00Z"}`
	const validWindow = `{"title":"Synthetic private routine","start_date":"2026-12-04T16:00:00Z","end_date":"2026-12-04T17:00:00Z","effort":2,"repeat_after":86400}`
	firstToken := humaTokenFor(t, &testuser1)
	secondToken := humaTokenFor(t, &testuser2)

	rec := humaRequest(t, e, http.MethodPost, path, validWindow, "", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodPost, path, badWindow, firstToken, "")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodGet, "/api/v2/projects", "", firstToken, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "Self Care")

	create := func(token string) models.Task {
		t.Helper()
		rec := humaRequest(t, e, http.MethodPost, path, validWindow, token, "")
		require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
		var task models.Task
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
		require.NotZero(t, task.ProjectID)
		require.Equal(t, models.TaskTypeSelfCare, task.TaskType)
		require.NotNil(t, task.Effort)
		require.Equal(t, 2, *task.Effort)
		return task
	}

	first := create(firstToken)
	another := create(firstToken)
	second := create(secondToken)
	require.NotEqual(t, first.ID, another.ID)
	require.Equal(t, first.ProjectID, another.ProjectID)
	require.NotEqual(t, first.ProjectID, second.ProjectID)

	rec = humaRequest(t, e, http.MethodGet, "/api/v2/tasks/"+strconv.FormatInt(first.ID, 10), "", secondToken, "")
	require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, rec.Code, rec.Body.String())
}
