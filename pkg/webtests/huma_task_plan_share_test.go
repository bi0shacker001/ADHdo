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

func TestTaskPlanShareV2(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	partner := humaTokenFor(t, &testuser2)

	rec := humaRequest(t, e, http.MethodPost, "/api/v2/projects", `{"title":"Our home"}`, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	var project models.Project
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &project))
	rec = humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/users", project.ID), `{"username":"user2","permission":1}`, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())

	create := func(body string) int64 {
		t.Helper()
		rec := humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/tasks", project.ID), body, owner, "")
		require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
		var task models.Task
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
		return task.ID
	}
	dishes := create(`{"title":"Do the dishes","task_type":"household_chore","effort":2}`)
	laundry := create(`{"title":"Fold the laundry","task_type":"household_chore","effort":2}`)
	letter := create(`{"title":"Answer the landlord","effort":1}`)

	planFor := func(token string) map[int64]models.TaskPlanItem {
		t.Helper()
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/task-plan?budget=20&timezone=UTC", "", token, "")
		require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
		var plan models.TaskPlan
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &plan))
		items := map[int64]models.TaskPlanItem{}
		for _, item := range append(append(plan.Selected, plan.Conflicts...), plan.Unfit...) {
			if item.ProjectID == project.ID {
				items[item.ID] = item
			}
		}
		return items
	}

	mine, theirs := planFor(owner), planFor(partner)
	for _, chore := range []int64{dishes, laundry} {
		_, ownerHas := mine[chore]
		_, partnerHas := theirs[chore]
		require.NotEqual(t, ownerHas, partnerHas, "each unclaimed chore goes to exactly one person today")
	}
	require.Len(t, mine, 2, "each person gets one chore and the ordinary task")
	require.Len(t, theirs, 2)
	for _, items := range []map[int64]models.TaskPlanItem{mine, theirs} {
		require.True(t, items[letter].Claimable, "an unassigned task can be claimed")
		require.False(t, items[letter].SharedToday, "ordinary tasks are not split")
		for id, item := range items {
			if id != letter {
				require.True(t, item.SharedToday)
				require.True(t, item.Claimable)
			}
		}
	}

	rec = humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/tasks/%d/assignees", letter), `{"user_id":2}`, owner, "")
	require.Less(t, rec.Code, 300, "%s", rec.Body.String())
	mine, theirs = planFor(owner), planFor(partner)
	require.NotContains(t, mine, letter, "someone else's task leaves your plan")
	require.Contains(t, theirs, letter)
	require.False(t, theirs[letter].Claimable)
}
