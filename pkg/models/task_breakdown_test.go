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

package models

import (
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateTaskBreakdown(t *testing.T) {
	const parentID = 4
	owner := &user.User{ID: 1}
	plan := TaskBreakdownPlan{
		Steps:       []string{"  Gather receipts  ", "Sort receipts", "File receipts", "Check payment", "Submit return"},
		Efforts:     []int{2, 3, 4, 5, 6},
		DependsOn:   [][]int{nil, nil, {0, 1}, nil, {3}},
		AssigneeIDs: []int64{0, 1},
	}

	t.Run("creates independently scored subtasks with only the dependencies asked for", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		var efforts []int
		tasks, err := CreateTaskBreakdown(s, owner, parentID, plan, func(_ *Task, effort int) {
			efforts = append(efforts, effort)
		})
		require.NoError(t, err)
		require.Len(t, tasks, 5)
		assert.Equal(t, []int{2, 3, 4, 5, 6}, efforts)
		assert.Equal(t, "Gather receipts", tasks[0].Title)
		require.NoError(t, s.Commit())
		events.CleanupPending(s)

		for _, task := range tasks {
			assert.EqualValues(t, 1, task.ProjectID)
			db.AssertExists(t, "task_relations", map[string]interface{}{
				"task_id": parentID, "other_task_id": task.ID, "relation_kind": RelationKindSubtask,
			}, false)
		}
		for step, waitsFor := range map[int][]int{2: {0, 1}, 4: {3}} {
			for _, dependency := range waitsFor {
				db.AssertExists(t, "task_relations", map[string]interface{}{
					"task_id": tasks[step].ID, "other_task_id": tasks[dependency].ID, "relation_kind": RelationKindBlocked,
				}, false)
			}
		}
		for _, step := range []int{0, 1, 3} {
			db.AssertMissing(t, "task_relations", map[string]interface{}{
				"task_id": tasks[step].ID, "relation_kind": RelationKindBlocked,
			})
		}
		db.AssertExists(t, "task_assignees", map[string]interface{}{"task_id": tasks[1].ID, "user_id": 1}, false)
		db.AssertMissing(t, "task_assignees", map[string]interface{}{"task_id": tasks[0].ID})

		retry := db.NewSession()
		defer retry.Close()
		_, err = CreateTaskBreakdown(retry, owner, parentID, plan, func(_ *Task, _ int) {
			t.Error("a repeat confirmation must stop before creating steps")
		})
		require.ErrorContains(t, err, "already has subtasks")
	})

	t.Run("rolls back steps and links together", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		tasks, err := CreateTaskBreakdown(s, owner, parentID, plan, func(_ *Task, _ int) {})
		require.NoError(t, err)
		require.NoError(t, s.Rollback())
		events.CleanupPending(s)
		for _, task := range tasks {
			db.AssertMissing(t, "tasks", map[string]interface{}{"id": task.ID})
			db.AssertMissing(t, "task_relations", map[string]interface{}{"other_task_id": task.ID})
		}
	})

	t.Run("authorizes the parent before preparing the write", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		_, err := CreateTaskBreakdown(s, &user.User{ID: 3}, parentID, plan, func(_ *Task, _ int) {
			t.Error("access was denied")
		})
		require.Error(t, err)
		assert.True(t, IsErrGenericForbidden(err) || IsErrTaskDoesNotExist(err), "%v", err)
	})

	for _, test := range []struct {
		name string
		plan TaskBreakdownPlan
	}{
		{"zero effort", TaskBreakdownPlan{Steps: []string{"A", "B"}, Efforts: []int{2, 0}}},
		{"effort above 20", TaskBreakdownPlan{Steps: []string{"A", "B"}, Efforts: []int{2, 21}}},
		{"no steps", TaskBreakdownPlan{}},
		{"missing estimate", TaskBreakdownPlan{Steps: []string{"A", "B"}, Efforts: []int{2}}},
		{"blank step", TaskBreakdownPlan{Steps: []string{"  "}, Efforts: []int{1}}},
		{"depends on a later step", TaskBreakdownPlan{Steps: []string{"A", "B"}, Efforts: []int{1, 1}, DependsOn: [][]int{{1}}}},
		{"depends on itself", TaskBreakdownPlan{Steps: []string{"A", "B"}, Efforts: []int{1, 1}, DependsOn: [][]int{nil, {1}}}},
		{"repeated dependency", TaskBreakdownPlan{Steps: []string{"A", "B"}, Efforts: []int{1, 1}, DependsOn: [][]int{nil, {0, 0}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			db.LoadAndAssertFixtures(t)
			s := db.NewSession()
			defer s.Close()

			_, err := CreateTaskBreakdown(s, owner, parentID, test.plan, func(_ *Task, _ int) {
				t.Error("invalid proposals must stop before creating steps")
			})
			require.Error(t, err)
			require.NoError(t, s.Commit())
			db.AssertMissing(t, "task_relations", map[string]interface{}{
				"task_id": parentID, "relation_kind": RelationKindSubtask,
			})
		})
	}
}

func TestTaskBreakdownEffort(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	const parentID = 4
	owner := &user.User{ID: 1}
	s := db.NewSession()
	defer s.Close()
	defer events.CleanupPending(s)

	plan := TaskBreakdownPlan{Steps: []string{"A", "B", "C", "D", "E", "F", "G"}, Efforts: []int{2, 3, 4, 5, 6, 7, 8}}
	efforts := map[string]int{"task #4 low prio": 5}
	assign := func(task *Task, effort int) { efforts[task.Title] = effort }
	readEffort := func(task *Task) int { return efforts[task.Title] }

	children, err := CreateTaskBreakdown(s, owner, parentID, plan, assign)
	require.NoError(t, err)
	total, isGroup, err := TaskBreakdownEffort(s, owner, parentID, readEffort)
	require.NoError(t, err)
	assert.True(t, isGroup)
	assert.EqualValues(t, 35, total)

	_, err = CreateTaskBreakdown(s, owner, children[0].ID, TaskBreakdownPlan{
		Steps:   []string{"A1", "A2"},
		Efforts: []int{3, 4},
	}, assign)
	require.NoError(t, err)
	total, _, err = TaskBreakdownEffort(s, owner, parentID, readEffort)
	require.NoError(t, err)
	assert.EqualValues(t, 40, total)

	efforts["A1"] = 6
	total, _, err = TaskBreakdownEffort(s, owner, parentID, readEffort)
	require.NoError(t, err)
	assert.EqualValues(t, 43, total)
}
