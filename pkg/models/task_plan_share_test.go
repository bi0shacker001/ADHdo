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
	"time"

	"github.com/stretchr/testify/require"
)

func TestSplitHouseholdChores(t *testing.T) {
	chores := []*Task{
		{ID: 1, Effort: Ptr(2)},
		{ID: 2, Effort: Ptr(2)},
		{ID: 3, Effort: Ptr(1)},
		{ID: 4, Effort: Ptr(5)},
	}
	personal := map[int64]map[int64]int64{7: {3: 4}}
	effortFor := func(task *Task, member int64) int64 {
		if effort, ok := personal[member][task.ID]; ok {
			return effort
		}
		return int64(*task.Effort)
	}
	room := map[int64]int64{7: 4, 9: 4}
	load := map[int64]int64{}

	split := splitHouseholdChores(chores, []int64{9, 7}, room, load, effortFor)
	require.Equal(t, int64(7), split[1], "a tie goes to the lower user id")
	require.Equal(t, int64(9), split[2], "the next chore goes to whoever has more room left")
	require.Equal(t, int64(9), split[3], "user 7 finds this chore hard, so it goes to user 9")
	require.Equal(t, int64(7), split[4], "a chore nobody has room for goes to whoever has the most left")
	require.Equal(t, map[int64]int64{7: 7, 9: 3}, load)

	again := splitHouseholdChores(chores, []int64{7, 9}, room, map[int64]int64{}, effortFor)
	require.Equal(t, split, again, "everyone computes the same split whatever order they list people in")

	held := splitHouseholdChores(chores[:1], []int64{7, 9}, room, map[int64]int64{7: 3}, effortFor)
	require.Equal(t, int64(9), held[1], "tasks a person already holds count against their room")
}

func TestDayBudgetFromSettings(t *testing.T) {
	// A Friday.
	now := time.Date(2026, time.December, 11, 9, 0, 0, 0, time.UTC)
	require.Equal(t, defaultDayBudget, dayBudgetFromSettings(nil, now))
	require.Equal(t, int64(5), dayBudgetFromSettings(map[string]interface{}{
		"effort_budgets": map[string]interface{}{"5": 5, "1": 9},
	}, now), "the weekday budget applies")
	require.Equal(t, int64(2), dayBudgetFromSettings(map[string]interface{}{
		"effort_budgets":      map[string]interface{}{"5": 5},
		"effort_budget_today": map[string]interface{}{"date": "2026-12-11", "budget": 2},
	}, now), "a change for today wins")
	require.Equal(t, int64(5), dayBudgetFromSettings(`{"effort_budgets":{"5":5},"effort_budget_today":{"date":"2026-12-10","budget":2}}`, now),
		"a change from yesterday no longer applies")
	require.Equal(t, defaultDayBudget, dayBudgetFromSettings(map[string]interface{}{
		"effort_budgets": map[string]interface{}{"5": -1},
	}, now), "a negative budget is ignored")
	require.Equal(t, defaultDayBudget, dayBudgetFromSettings(map[string]interface{}{
		"effort_budgets": map[string]interface{}{"5": 2.5},
	}, now), "a fractional budget is ignored")
}
