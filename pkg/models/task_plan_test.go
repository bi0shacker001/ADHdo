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

func TestBuildTaskPlan(t *testing.T) {
	now := time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC)
	older := now.AddDate(0, 0, -3)
	dueToday := now.Add(3 * time.Hour)
	tomorrow := now.AddDate(0, 0, 1)
	tasks := []*Task{
		{ID: 10, Effort: Ptr(20), DueDate: dueToday},
		{ID: 30, Effort: Ptr(15), DoneAt: older},
		{ID: 31, Effort: Ptr(15), DoneAt: older},
		{ID: 11, Effort: Ptr(20), DueDate: dueToday, RecommendAfter: &tomorrow},
		{ID: 42, Effort: Ptr(1)},
		{ID: 41, Effort: Ptr(1)},
		{ID: 43, Effort: Ptr(1), Done: true},
		{ID: 44},
		{ID: 45, Effort: Ptr(1), RecommendAfter: &tomorrow},
		{ID: 46, Effort: Ptr(20), RelatedTasks: RelatedTaskMap{
			RelationKindSubtask: []*Task{{ID: 41}},
		}},
	}
	plan := buildTaskPlan(tasks, now, 23)
	require.Equal(t, int64(22), plan.Used)
	require.Len(t, plan.Selected, 3)
	require.Equal(t, int64(10), plan.Selected[0].ID)
	require.Equal(t, int64(41), plan.Selected[1].ID)
	require.Equal(t, int64(42), plan.Selected[2].ID)
	require.Len(t, plan.Conflicts, 1)
	require.Equal(t, int64(11), plan.Conflicts[0].ID)
	require.Equal(t, tomorrow, plan.Conflicts[0].RecommendedAt)
	require.Equal(t, &dueToday, plan.Conflicts[0].Deadline)
	require.Len(t, plan.Unfit, 2)
	require.Equal(t, int64(30), plan.Unfit[0].ID)

	plan = buildTaskPlan(tasks, now, 0)
	require.Empty(t, plan.Selected)
	require.Len(t, plan.Conflicts, 2)
}

func TestTaskPlanRecurrence(t *testing.T) {
	now := time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC)
	created := now.Add(-74 * time.Hour)
	lastDone := now.Add(-3 * time.Hour)
	base := Task{ID: 1, Effort: Ptr(2), Created: created, DoneAt: lastDone, RepeatAfter: 24 * 3600}
	chore := base
	chore.RepeatMode = TaskRepeatModeFromCurrentDate
	require.Equal(t, now.Add(21*time.Hour), taskRecommendation(&chore))
	require.Empty(t, buildTaskPlan([]*Task{&chore}, now, 10).Selected)
	require.Equal(t, now.Add(24*time.Hour), nextRecommendation(&chore, now, now))

	fixed := base
	require.Equal(t, now.Add(-2*time.Hour), taskRecommendation(&fixed))
	plan := buildTaskPlan([]*Task{&fixed}, now, 10)
	require.Len(t, plan.Selected, 1)
	require.Equal(t, now.Add(22*time.Hour), plan.Selected[0].SkipUntil)
	fixed.RecommendAfter = &plan.Selected[0].SkipUntil
	require.Empty(t, buildTaskPlan([]*Task{&fixed}, now, 10).Selected)
	require.Equal(t, lastDone, fixed.DoneAt)

	monthly := Task{
		Effort: Ptr(1), RepeatMode: TaskRepeatModeMonth,
		DueDate: time.Date(2026, time.January, 31, 12, 0, 0, 0, time.UTC),
	}
	next := &Task{Done: true}
	setTaskDatesMonthRepeat(&monthly, next, now)
	require.False(t, next.Done)
	require.Equal(t, time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC), next.DueDate)
}

func TestTaskPlanBudgetsLeavesIndependentlyOfParentEstimate(t *testing.T) {
	now := time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC)
	leaves := []*Task{
		{ID: 3, Effort: Ptr(5)},
		{ID: 4, Effort: Ptr(5)},
		{ID: 5, Effort: Ptr(5)},
		{ID: 6, Effort: Ptr(5)},
		{ID: 7, Effort: Ptr(5)},
	}
	group := &Task{ID: 2, RelatedTasks: RelatedTaskMap{RelationKindSubtask: leaves[3:]}}
	parent := &Task{
		ID: 1, Effort: Ptr(12),
		RelatedTasks: RelatedTaskMap{RelationKindSubtask: append([]*Task{group}, leaves[:3]...)},
	}
	tasks := append([]*Task{parent, group}, leaves...)
	plan := buildTaskPlan(tasks, now, 25)
	require.Equal(t, int64(25), plan.Used)
	require.Len(t, plan.Selected, len(leaves))
	for i, item := range plan.Selected {
		require.Equal(t, leaves[i].ID, item.ID)
		require.Equal(t, 5, item.Effort)
	}
	require.Empty(t, plan.Conflicts)
	require.Empty(t, plan.Unfit)
}

func TestTaskPlanSelfCareWindow(t *testing.T) {
	start := time.Date(2026, time.December, 3, 14, 0, 0, 0, time.UTC)
	end := start.Add(15 * time.Minute)
	next := start.AddDate(0, 0, 1)
	routine := &Task{
		ID: 1, TaskType: TaskTypeSelfCare, Effort: Ptr(1),
		StartDate: start, EndDate: end, RepeatAfter: 86400,
	}
	tasks := []*Task{routine}
	for _, tt := range []struct {
		name string
		now  time.Time
		open bool
	}{
		{"before", start.Add(-time.Second), false},
		{"inclusive start", start, true},
		{"during", end.Add(-time.Second), true},
		{"exclusive end", end, false},
		{"next window", next, true},
		{"after seven missed days", start.AddDate(0, 0, 7), true},
		{"after seven missed windows", end.AddDate(0, 0, 7), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plan := buildTaskPlan(tasks, tt.now, 1)
			if tt.open {
				require.Len(t, plan.Selected, 1)
				require.Equal(t, routine.ID, plan.Selected[0].ID)
			} else {
				require.Empty(t, plan.Selected)
			}
			require.Empty(t, plan.Conflicts)
			require.Empty(t, plan.Unfit)
		})
	}
	first := buildTaskPlan(tasks, start, 1)
	require.Equal(t, next, first.Selected[0].SkipUntil)
	routine.RecommendAfter = &first.Selected[0].SkipUntil
	require.Empty(t, buildTaskPlan(tasks, start.Add(time.Minute), 1).Selected)
	require.Len(t, buildTaskPlan(tasks, next, 1).Selected, 1)
	require.Zero(t, routine.DoneAt)
	require.Equal(t, start, routine.StartDate)
	require.Equal(t, end, routine.EndDate)

	ordinary := *routine
	ordinary.TaskType = TaskTypeOrdinary
	ordinary.RepeatAfter = 0
	ordinary.RecommendAfter = nil
	require.Len(t, buildTaskPlan([]*Task{&ordinary}, end, 1).Selected, 1)
}

func TestTaskPlanSelfCareWithoutWindowStaysOutOfRecommendations(t *testing.T) {
	now := time.Date(2026, time.December, 4, 14, 0, 0, 0, time.UTC)
	weekAgo := now.AddDate(0, 0, -7)
	legacy := &Task{ID: 1, TaskType: TaskTypeSelfCare, Effort: Ptr(1), Created: weekAgo, DueDate: weekAgo}
	startOnly := &Task{ID: 2, TaskType: TaskTypeSelfCare, Effort: Ptr(1), StartDate: weekAgo}
	reversed := &Task{ID: 3, TaskType: TaskTypeSelfCare, Effort: Ptr(1), StartDate: now, EndDate: weekAgo}
	chore := &Task{ID: 4, TaskType: TaskTypeHouseholdChore, Effort: Ptr(1), Created: weekAgo}

	plan := buildTaskPlan([]*Task{legacy, startOnly, reversed, chore}, now, 1)
	require.Len(t, plan.Selected, 1)
	require.Equal(t, chore.ID, plan.Selected[0].ID)
	require.Empty(t, plan.Unfit)
	require.Empty(t, plan.Conflicts)
	require.Equal(t, weekAgo, legacy.DueDate)

	startOnly.StartDate = now
	startOnly.EndDate = now.Add(time.Hour)
	plan = buildTaskPlan([]*Task{startOnly}, now, 1)
	require.Len(t, plan.Selected, 1)
	require.Equal(t, startOnly.ID, plan.Selected[0].ID)
}

func TestTaskPlanSelfCareWindowCadence(t *testing.T) {
	start := time.Date(2026, time.January, 31, 14, 0, 0, 0, time.UTC)
	routine := &Task{
		ID: 1, TaskType: TaskTypeSelfCare, Effort: Ptr(1),
		StartDate: start, EndDate: start.Add(15 * time.Minute),
		RepeatMode: TaskRepeatModeMonth,
	}
	february := time.Date(2026, time.February, 28, 14, 0, 0, 0, time.UTC)
	require.Len(t, buildTaskPlan([]*Task{routine}, february, 1).Selected, 1)
	require.Empty(t, buildTaskPlan([]*Task{routine}, february.Add(15*time.Minute), 1).Selected)

	routine.RepeatMode = TaskRepeatModeFromCurrentDate
	routine.RepeatAfter = 86400
	routine.DoneAt = start.Add(5 * time.Minute)
	ready := routine.DoneAt.Add(24 * time.Hour)
	require.Empty(t, buildTaskPlan([]*Task{routine}, ready.Add(-time.Second), 1).Selected)
	require.Len(t, buildTaskPlan([]*Task{routine}, ready, 1).Selected, 1)

	routine.RepeatAfter = 0
	require.Empty(t, buildTaskPlan([]*Task{routine}, ready, 1).Selected)
}

func TestTaskPlanSelfCareCompletionAfterMissedWindows(t *testing.T) {
	start := time.Date(2026, time.December, 3, 14, 0, 0, 0, time.UTC)
	routine := &Task{
		TaskType: TaskTypeSelfCare, Effort: Ptr(1), RepeatAfter: 86400,
		StartDate: start, EndDate: start.Add(15 * time.Minute),
	}
	completed := start.AddDate(0, 0, 7).Add(5 * time.Minute)
	updated := *routine
	updated.Done = true
	setTaskDatesDefault(routine, &updated, completed)
	updated.DoneAt = completed
	next := start.AddDate(0, 0, 8)
	require.Equal(t, next, updated.StartDate)
	require.Equal(t, next.Add(15*time.Minute), updated.EndDate)
	require.Empty(t, buildTaskPlan([]*Task{&updated}, completed, 1).Selected)
	require.Len(t, buildTaskPlan([]*Task{&updated}, next, 1).Selected, 1)
}

func TestTaskPlanPrioritizesFlexibleChoreNeed(t *testing.T) {
	now := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)
	daily := &Task{
		ID: 1, TaskType: TaskTypeHouseholdChore, Effort: Ptr(1),
		RepeatMode: TaskRepeatModeFromCurrentDate, RepeatAfter: 86400,
		DoneAt: now.AddDate(0, 0, -2), DueDate: now.AddDate(0, 0, -1),
	}
	monthly := &Task{
		ID: 2, TaskType: TaskTypeHouseholdChore, Effort: Ptr(1),
		RepeatMode: TaskRepeatModeFromCurrentDate, RepeatAfter: 30 * 86400,
		DoneAt: now.AddDate(0, 0, -40), DueDate: now.AddDate(0, 0, -10),
	}
	hardDeadline := &Task{ID: 3, Effort: Ptr(1), DueDate: now.Add(time.Hour)}

	plan := buildTaskPlan([]*Task{monthly, daily, hardDeadline}, now, 2)
	require.Len(t, plan.Selected, 2)
	require.Equal(t, hardDeadline.ID, plan.Selected[0].ID)
	require.Equal(t, daily.ID, plan.Selected[1].ID)
	require.Nil(t, plan.Selected[1].Deadline)
	require.Len(t, plan.Unfit, 1)
	require.Equal(t, monthly.ID, plan.Unfit[0].ID)
	require.Empty(t, plan.Conflicts)

	plan = buildTaskPlan([]*Task{monthly, daily, hardDeadline}, now, 0)
	require.Empty(t, plan.Selected)
	require.Len(t, plan.Conflicts, 1)
	require.Equal(t, hardDeadline.ID, plan.Conflicts[0].ID)
}

func TestTaskPlanSelfCareCarryOver(t *testing.T) {
	start := time.Date(2026, time.December, 1, 7, 0, 0, 0, time.UTC)
	routine := &Task{
		ID: 1, TaskType: TaskTypeSelfCare, Effort: Ptr(1), RepeatAfter: 86400,
		StartDate: start, EndDate: start.Add(2 * time.Hour),
	}
	afterWindow := time.Date(2026, time.December, 11, 12, 0, 0, 0, time.UTC)

	// Expire is the default: a missed window is gone.
	require.Empty(t, buildTaskPlan([]*Task{routine}, afterWindow, 1).Selected)

	// Carry over keeps the missed routine available until it is done.
	routine.CarryOver = Ptr(true)
	require.Len(t, buildTaskPlan([]*Task{routine}, afterWindow, 1).Selected, 1)
	require.Len(t, buildTaskPlan([]*Task{routine}, afterWindow.Add(18*time.Hour), 1).Selected, 1)

	// Done inside today's window: nothing carries until the next window.
	routine.DoneAt = time.Date(2026, time.December, 11, 7, 30, 0, 0, time.UTC)
	require.Empty(t, buildTaskPlan([]*Task{routine}, afterWindow, 1).Selected)

	// A one-time routine never carries over past its window.
	once := &Task{
		ID: 2, TaskType: TaskTypeSelfCare, Effort: Ptr(1), CarryOver: Ptr(true),
		StartDate: start, EndDate: start.Add(2 * time.Hour),
	}
	require.Empty(t, buildTaskPlan([]*Task{once}, afterWindow, 1).Selected)
}
