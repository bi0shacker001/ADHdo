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
	"fmt"
	"net/http"
	"testing"

	"code.vikunja.io/api/pkg/models"

	"github.com/stretchr/testify/require"
)

func TestTaskMyEffortV2(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	partner := humaTokenFor(t, &testuser2)

	rec := humaRequest(t, e, http.MethodPost, "/api/v2/projects", `{"title":"Shared chores"}`, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	var project models.Project
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &project))
	rec = humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/users", project.ID), `{"username":"user2","permission":1}`, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/tasks", project.ID), `{"title":"Mow the lawn","task_type":"household_chore"}`, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	var task models.Task
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
	path := fmt.Sprintf("/api/v2/tasks/%d/my-effort", task.ID)

	set := func(token string, effort int) models.MyTaskEffort {
		t.Helper()
		rec := humaRequest(t, e, http.MethodPut, path, fmt.Sprintf(`{"effort":%d}`, effort), token, "")
		require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
		var mine models.MyTaskEffort
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &mine))
		return mine
	}
	read := func(token string) models.MyTaskEffort {
		t.Helper()
		rec := humaRequest(t, e, http.MethodGet, path, "", token, "")
		require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
		var mine models.MyTaskEffort
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &mine))
		return mine
	}
	planEffort := func(token string) int {
		t.Helper()
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/task-plan?budget=20&timezone=UTC", "", token, "")
		require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
		var plan models.TaskPlan
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &plan))
		for _, item := range append(append(plan.Selected, plan.Conflicts...), plan.Unfit...) {
			if item.ID == task.ID {
				return item.Effort
			}
		}
		t.Fatalf("the task is missing from the plan")
		return 0
	}

	first := set(partner, 4)
	require.Equal(t, 4, *first.Default, "whoever sizes the task first sets the default")
	require.False(t, first.Personal)
	require.True(t, first.SetsDefault)

	mine := set(owner, 9)
	require.Equal(t, 9, *mine.Effort)
	require.Equal(t, 4, *mine.Default, "a later value is kept for that person only")
	require.True(t, mine.Personal)
	require.False(t, mine.SetsDefault)
	require.Equal(t, 4, *read(partner).Effort)
	require.Equal(t, 9, planEffort(owner))
	require.Equal(t, 4, planEffort(partner))

	back := set(owner, 0)
	require.Equal(t, 4, *back.Effort)
	require.False(t, back.Personal, "zero goes back to the shared default")
	require.Equal(t, 4, planEffort(owner))

	changed := set(partner, 6)
	require.Equal(t, 6, *changed.Default, "whoever set the default can still change it")
	require.Equal(t, 6, *read(owner).Effort)
}
