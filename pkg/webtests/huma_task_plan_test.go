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
	"net/url"
	"slices"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"

	"github.com/stretchr/testify/require"
)

func TestTaskPlanV2(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)
	projectPath := "/api/v2/projects/1/tasks"
	const planPath = "/api/v2/task-plan?budget=25&timezone=UTC"

	rec := humaRequest(t, e, http.MethodGet, planPath, "", "", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodGet, "/api/v2/task-plan?budget=25&timezone=Local", "", token, "")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%s", rec.Body.String())

	for _, invalid := range []string{"21", "-1", "1.5"} {
		rec := humaRequest(t, e, http.MethodPost, projectPath, fmt.Sprintf(`{"title":"invalid","effort":%s}`, invalid), token, "")
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%s", rec.Body.String())
	}

	rec = humaRequest(t, e, http.MethodPost, projectPath, `{"title":"Effort test","effort":1}`, token, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	var task models.Task
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
	require.NotNil(t, task.Effort)
	require.Equal(t, 1, *task.Effort)
	taskPath := fmt.Sprintf("/api/v2/tasks/%d", task.ID)

	rec = humaRequest(t, e, http.MethodPatch, taskPath, `[{"op":"add","path":"/effort","value":20}]`, token, "application/json-patch+json")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodGet, taskPath, "", token, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
	require.NotNil(t, task.Effort)
	require.Equal(t, 20, *task.Effort)

	rec = humaRequest(t, e, http.MethodPut, taskPath, `{"title":"Effort test renamed"}`, token, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())

	readPlan := func(authToken string) models.TaskPlan {
		t.Helper()
		rec := humaRequest(t, e, http.MethodGet, planPath, "", authToken, "")
		require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		var plan models.TaskPlan
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &plan))
		return plan
	}
	plan := readPlan(token)
	require.Len(t, plan.Selected, 1)
	require.Equal(t, task.ID, plan.Selected[0].ID)
	require.Equal(t, int64(20), plan.Used)
	require.Empty(t, readPlan(humaTokenFor(t, &testuser15)).Selected)

	skip := fmt.Sprintf(`[{"op":"add","path":"/recommend_after","value":%q}]`, plan.Selected[0].SkipUntil.Format("2006-01-02T15:04:05Z07:00"))
	rec = humaRequest(t, e, http.MethodPatch, taskPath, skip, token, "application/json-patch+json")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	require.Empty(t, readPlan(token).Selected)

	rec = humaRequest(t, e, http.MethodPatch, taskPath, `[{"op":"add","path":"/effort","value":0}]`, token, "application/json-patch+json")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodGet, taskPath, "", token, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
	require.Nil(t, task.Effort)
	require.NotNil(t, task.RecommendAfter)
	require.False(t, task.Done)
	require.True(t, task.DoneAt.IsZero())
	require.True(t, task.DueDate.IsZero())
}

func TestTaskBreakdownV2(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)
	rec := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/tasks", `{"title":"Clean house","effort":5}`, token, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	var parent models.Task
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &parent))
	path := fmt.Sprintf("/api/v2/tasks/%d/breakdown", parent.ID)

	// Steps only wait for one another when asked; chain them here so only the first is ready.
	steps := `{"steps":[{"title":"Room A","effort":2},{"title":"Room B","effort":3,"depends_on":[0]},{"title":"Room C","effort":4,"depends_on":[1]},{"title":"Room D","effort":5,"depends_on":[2]},{"title":"Room E","effort":6,"depends_on":[3]},{"title":"Room F","effort":7,"depends_on":[4]},{"title":"Room G","effort":8,"depends_on":[5]}]}`
	rec = humaRequest(t, e, http.MethodPost, path, steps, token, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodGet, path, "", token, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	var summary struct {
		Effort   int  `json:"effort"`
		HasSteps bool `json:"has_steps"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &summary))
	require.Equal(t, 35, summary.Effort)
	require.True(t, summary.HasSteps)

	rec = humaRequest(t, e, http.MethodGet, "/api/v2/task-plan?budget=35&timezone=UTC", "", token, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	var plan models.TaskPlan
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &plan))
	require.Len(t, plan.Selected, 1)
	require.Equal(t, "Room A", plan.Selected[0].Title)
	require.EqualValues(t, 2, plan.Used)

	stepPath := fmt.Sprintf("/api/v2/tasks/%d", plan.Selected[0].ID)
	rec = humaRequest(t, e, http.MethodPatch, stepPath, `[{"op":"add","path":"/effort","value":4}]`, token, "application/json-patch+json")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodGet, path, "", token, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &summary))
	require.Equal(t, 37, summary.Effort)

	rec = humaRequest(t, e, http.MethodGet, path, "", humaTokenFor(t, &testuser15), "")
	require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, rec.Code, "%s", rec.Body.String())
}

func TestTaskPlanSelfCareOwnerWindowV2(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	rec := humaRequest(t, e, http.MethodPost, "/api/v2/projects", `{"title":"Personal routines","area_visibility":"private"}`, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	var project models.Project
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &project))

	start := time.Date(2026, time.December, 3, 14, 0, 0, 0, time.UTC)
	end := start.Add(15 * time.Minute)
	projectTasks := fmt.Sprintf("/api/v2/projects/%d/tasks", project.ID)
	payload := fmt.Sprintf(`{"title":"Private window marker","task_type":"self_care","effort":1,"repeat_after":86400,"start_date":%q,"end_date":%q}`, start.Format(time.RFC3339), end.Format(time.RFC3339))
	rec = humaRequest(t, e, http.MethodPost, projectTasks, payload, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())

	// The API uses the server clock. Replay the same read path at fixed instants.
	s := db.NewReadSession()
	defer s.Close()
	expired, err := models.ReadTaskPlan(s, &testuser1, end, 1)
	require.NoError(t, err)
	require.Empty(t, expired.Selected)
	open, err := models.ReadTaskPlan(s, &testuser1, start.AddDate(0, 0, 1), 1)
	require.NoError(t, err)
	require.Len(t, open.Selected, 1)
	require.Equal(t, "Private window marker", open.Selected[0].Title)

	other, err := models.ReadTaskPlan(s, &testuser2, start.AddDate(0, 0, 1), 1)
	require.NoError(t, err)
	require.Empty(t, other.Selected)
	require.Empty(t, other.Conflicts)
	require.Empty(t, other.Unfit)
	require.Zero(t, other.Used)

	rec = humaRequest(t, e, http.MethodGet, "/api/v2/tasks?filter=task_type%20%3D%20self_care", "", owner, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	require.Contains(t, rec.Body.String(), "Private window marker")
}

func TestTaskPlanReadOnlyProjectDoesNotSpendEffort(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	writer := humaTokenFor(t, &testuser1)
	reader := humaTokenFor(t, &testuser2)

	createProject := func(token string, title string) int64 {
		t.Helper()
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/projects", fmt.Sprintf(`{"title":%q}`, title), token, "")
		require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
		var project models.Project
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &project))
		return project.ID
	}

	shared := createProject(writer, "Read-only shared work")
	own := createProject(reader, "Work I can do")
	rec := humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/users", shared), `{"username":"user2","permission":0}`, writer, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/tasks", shared), `{"title":"Read-only priority","effort":1,"priority":5}`, writer, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	rec = humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/tasks", own), `{"title":"Ready and writable","effort":1}`, reader, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())

	rec = humaRequest(t, e, http.MethodGet, "/api/v2/task-plan?budget=1&timezone=UTC", "", reader, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	var plan models.TaskPlan
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &plan))
	require.Len(t, plan.Selected, 1)
	require.Equal(t, "Ready and writable", plan.Selected[0].Title)
	require.EqualValues(t, 1, plan.Used)
}

func TestTaskPlanQuietHomeDeadlineIgnoresRecurrenceCadence(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)

	for _, body := range []string{
		`{"title":"Return the keys","due_date":"2026-12-04T16:00:00Z"}`,
		`{"title":"Interval cadence","due_date":"2026-11-27T16:00:00Z","repeat_after":604800}`,
		`{"title":"Monthly cadence","due_date":"2026-11-04T16:00:00Z","repeat_mode":1}`,
	} {
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/tasks", body, token, "")
		require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	}

	query := url.Values{
		"filter":   {"done = false && task_type != self_care && recurring = false && due_date >= 2026-11-01T00:00:00Z && due_date < 2026-12-05T00:00:00Z"},
		"per_page": {"1"},
	}
	rec := humaRequest(t, e, http.MethodGet, "/api/v2/tasks?"+query.Encode(), "", token, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	var page struct {
		Items []models.Task `json:"items"`
		Total int           `json:"total"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	require.Equal(t, 1, page.Total)
	require.Len(t, page.Items, 1)
	require.Equal(t, "Return the keys", page.Items[0].Title)
	require.Nil(t, page.Items[0].Effort)
}

func TestTaskFilterUnsized(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)

	project := humaRequest(t, e, http.MethodPost, "/api/v2/projects", `{"title":"Unsized check"}`, token, "")
	require.Equal(t, http.StatusCreated, project.Code, "%s", project.Body.String())
	var created models.Project
	require.NoError(t, json.Unmarshal(project.Body.Bytes(), &created))

	for _, body := range []string{
		`{"title":"Nobody sized this"}`,
		`{"title":"Already sized","effort":3}`,
		`{"title":"Cleared estimate","effort":0}`,
	} {
		rec := humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/tasks", created.ID), body, token, "")
		require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	}

	titles := func(filter string) []string {
		t.Helper()
		query := url.Values{"filter": {filter}, "sort_by": {"title"}}
		rec := humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/projects/%d/tasks?", created.ID)+query.Encode(), "", token, "")
		require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
		var page struct {
			Items []models.Task `json:"items"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
		out := make([]string, 0, len(page.Items))
		for _, task := range page.Items {
			out = append(out, task.Title)
		}
		return out
	}

	require.Equal(t, []string{"Cleared estimate", "Nobody sized this"}, titles("done = false && unsized = true"))
	require.Equal(t, []string{"Already sized"}, titles("done = false && unsized = false"))
}

func TestTaskCompletionHistoryV2(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	stranger := humaTokenFor(t, &testuser2)

	rec := humaRequest(t, e, http.MethodPost, "/api/v2/self-care/tasks",
		`{"title":"Stretch","start_date":"2026-12-01T07:00:00Z","end_date":"2026-12-01T09:00:00Z","repeat_after":86400,"carry_over":true}`, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
	var routine models.Task
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &routine))
	require.NotNil(t, routine.CarryOver)
	require.True(t, *routine.CarryOver)

	for range 2 {
		rec = humaRequest(t, e, http.MethodPatch, fmt.Sprintf("/api/v2/tasks/%d", routine.ID),
			`{"done":true}`, owner, "application/merge-patch+json")
		require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	}

	rec = humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/tasks/%d/completions", routine.ID), "", owner, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	var history struct {
		Items []models.TaskCompletion `json:"items"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &history))
	require.Len(t, history.Items, 2, "a repeating routine keeps one record per completion")
	require.Equal(t, testuser1.ID, history.Items[0].UserID)

	rec = humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/tasks/%d", routine.ID), "", owner, "")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &routine))
	require.True(t, *routine.CarryOver, "completing a routine keeps its carry-over setting")

	rec = humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/tasks/%d/completions", routine.ID), "", stranger, "")
	require.NotEqual(t, http.StatusOK, rec.Code, "another account can't read a private routine's history")
}

func TestTaskPlanCountsPointsDoneToday(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)

	project := humaRequest(t, e, http.MethodPost, "/api/v2/projects", `{"title":"Budget check"}`, token, "")
	require.Equal(t, http.StatusCreated, project.Code, "%s", project.Body.String())
	var created models.Project
	require.NoError(t, json.Unmarshal(project.Body.Bytes(), &created))
	var ids []int64
	for _, body := range []string{`{"title":"Done first","effort":2}`, `{"title":"Still open","effort":2}`} {
		rec := humaRequest(t, e, http.MethodPost, fmt.Sprintf("/api/v2/projects/%d/tasks", created.ID), body, token, "")
		require.Equal(t, http.StatusCreated, rec.Code, "%s", rec.Body.String())
		var task models.Task
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
		ids = append(ids, task.ID)
	}
	read := func(budget int64) models.TaskPlan {
		t.Helper()
		rec := humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/task-plan?budget=%d&timezone=UTC", budget), "", token, "")
		require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		var plan models.TaskPlan
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &plan))
		return plan
	}
	// Other tests may already have marked tasks done for this user today, so count from here.
	before := read(100).DoneToday

	rec := humaRequest(t, e, http.MethodPatch, fmt.Sprintf("/api/v2/tasks/%d", ids[0]), `{"done":true}`, token, "application/merge-patch+json")
	require.Equal(t, http.StatusOK, rec.Code, "%s", rec.Body.String())

	plan := read(before + 4)
	require.Equal(t, before+2, plan.DoneToday)
	require.True(t, slices.ContainsFunc(plan.Selected, func(item models.TaskPlanItem) bool { return item.ID == ids[1] }))

	// Lowering the budget below what was already done leaves nothing to suggest.
	plan = read(before + 2)
	require.Equal(t, before+2, plan.DoneToday)
	require.False(t, slices.ContainsFunc(plan.Selected, func(item models.TaskPlanItem) bool { return item.ID == ids[1] }))
}
