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
	"cmp"
	"slices"
	"time"

	"code.vikunja.io/api/pkg/web"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// TaskPlanItem is a single recommendation for the current task, including for recurring tasks.
type TaskPlanItem struct {
	ID            int64      `json:"id"`
	ProjectID     int64      `json:"project_id"`
	Title         string     `json:"title"`
	Effort        int        `json:"effort"`
	Deadline      *time.Time `json:"deadline,omitempty"`
	RecommendedAt time.Time  `json:"recommended_at"`
	SkipUntil     time.Time  `json:"skip_until" doc:"Send this value as the task's recommend_after to skip its current recommendation."`
	Claimable     bool       `json:"claimable" doc:"Nobody is assigned to this task yet, so you can claim it."`
	SharedToday   bool       `json:"shared_today" doc:"This unclaimed household chore is your share of today's chores in a shared project. Everyone who can do the project's chores gets a share that fits their own budget."`
}

type TaskPlan struct {
	Selected  []TaskPlanItem `json:"selected"`
	Conflicts []TaskPlanItem `json:"conflicts" doc:"Tasks whose deadline conflicts with their recommendation date or today's available effort."`
	Unfit     []TaskPlanItem `json:"unfit" doc:"Ready tasks that exceed the remaining effort budget and have no deadline conflict."`
	Used      int64          `json:"used"`
	DoneToday int64          `json:"done_today" doc:"Effort points the account completed today. They count against today's budget even if the budget is lowered later."`
}

func ReadTaskPlan(s *xorm.Session, a web.Auth, now time.Time, budget int64) (TaskPlan, error) {
	accessible, err := accessibleProjectIDsCond(s, a, "tasks.project_id")
	if err != nil {
		return TaskPlan{}, err
	}
	var tasks []*Task
	err = s.Table("tasks").Select("tasks.*").
		Join("INNER", "projects", "projects.id = tasks.project_id").
		Where(accessible).
		And(taskNotDeletedCond("tasks")).
		And(builder.IsNull{"projects.deleted_at"}).
		And(builder.Eq{"tasks.done": false, "projects.is_archived": false}).
		And(builder.Gt{"tasks.effort": 0}).
		Find(&tasks)
	if err != nil {
		return TaskPlan{}, err
	}

	// Read-only projects remain visible through task lists and deadlines,
	// but their tasks must not spend a user's actionable effort budget.
	projectIDs := make([]int64, 0)
	seenProjects := make(map[int64]bool)
	for _, task := range tasks {
		if !seenProjects[task.ProjectID] {
			seenProjects[task.ProjectID] = true
			projectIDs = append(projectIDs, task.ProjectID)
		}
	}
	permissions, err := checkReadPermissionsForProjects(s, a, projectIDs)
	if err != nil {
		return TaskPlan{}, err
	}
	tasks = slices.DeleteFunc(tasks, func(task *Task) bool {
		permission := permissions[task.ProjectID]
		return permission == nil || !permission.canRead || permission.maxPermission < int(PermissionWrite)
	})

	// Use the same permission-filtered relations as the task API. Trash does not
	// make a task a decomposed parent, and hidden cross-project children stay hidden.
	if len(tasks) > 0 {
		ids := make([]int64, 0, len(tasks))
		byID := make(map[int64]*Task, len(tasks))
		for _, task := range tasks {
			task.RelatedTasks = make(RelatedTaskMap)
			ids = append(ids, task.ID)
			byID[task.ID] = task
		}
		if err := addRelatedTasksToTasks(s, ids, byID, a); err != nil {
			return TaskPlan{}, err
		}
	}
	// Other people's tasks leave the plan, and unclaimed chores in shared projects are split
	// so each person sees their own share. This uses shared default efforts, so it comes first.
	tasks, own, err := keepTasksForPerson(s, a, tasks, now)
	if err != nil {
		return TaskPlan{}, err
	}
	// Each person plans with their own effort where they set one.
	if err := applyPersonalEfforts(s, a, tasks); err != nil {
		return TaskPlan{}, err
	}
	doneToday, err := effortDoneToday(s, a, now)
	if err != nil {
		return TaskPlan{}, err
	}
	plan := buildTaskPlan(tasks, now, max(0, budget-doneToday))
	plan.DoneToday = doneToday
	markOwnership(&plan, own)
	return plan, nil
}

// effortDoneToday sums the effort, the account's own where it set one, of every task the
// account marked done since the start of today in the caller's time zone.
func effortDoneToday(s *xorm.Session, a web.Auth, now time.Time) (int64, error) {
	if _, isLinkShare := a.(*LinkSharing); isLinkShare || a == nil {
		return 0, nil
	}
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var total struct {
		Points int64 `xorm:"points"`
	}
	_, err := s.Table("task_completions").
		Select("COALESCE(SUM(COALESCE(task_user_efforts.effort, tasks.effort)), 0) AS points").
		Join("INNER", "tasks", "tasks.id = task_completions.task_id").
		Join("LEFT", "task_user_efforts", "task_user_efforts.task_id = tasks.id AND task_user_efforts.user_id = task_completions.user_id AND tasks.effort IS NOT NULL").
		Where(builder.Eq{"task_completions.user_id": a.GetID()}).
		And(builder.Gte{"task_completions.done_at": startOfDay}).
		Get(&total)
	return total.Points, err
}

func buildTaskPlan(tasks []*Task, now time.Time, budget int64) TaskPlan {
	tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	plan := TaskPlan{
		Selected:  []TaskPlanItem{},
		Conflicts: []TaskPlanItem{},
		Unfit:     []TaskPlanItem{},
	}
	candidates := make([]*Task, 0, len(tasks))
	for _, task := range tasks {
		if isPlanCandidate(task) {
			candidates = append(candidates, task)
		}
	}
	sortPlanCandidates(candidates, now)

	for _, task := range candidates {
		ready := taskRecommendation(task)
		skipUntil := nextRecommendation(task, now, tomorrow)
		if task.hasSelfCareWindow() {
			start, end, next := selfCareWindow(task, now)
			ready = start
			if task.RecommendAfter != nil {
				ready = laterDate(ready, *task.RecommendAfter)
			}
			// A missed window expires unless the routine carries over, in which
			// case it stays available from the window's start until it is done.
			missed := task.CarryOver != nil && *task.CarryOver && task.isRepeating() && !now.Before(start) && task.DoneAt.Before(start)
			if now.Before(ready) || (!now.Before(end) && !missed) {
				continue
			}
			skipUntil = next
		}
		item := TaskPlanItem{
			ID: task.ID, ProjectID: task.ProjectID, Title: task.Title, Effort: *task.Effort,
			RecommendedAt: ready, SkipUntil: skipUntil,
		}
		dueToday := deadlineBefore(task, tomorrow)
		if taskHasPlanningDeadline(task) {
			item.Deadline = &task.DueDate
		}
		switch {
		case item.Deadline != nil && ready.After(*item.Deadline):
			plan.Conflicts = append(plan.Conflicts, item)
		case ready.After(now):
			continue
		case int64(item.Effort) <= budget-plan.Used:
			plan.Used += int64(item.Effort)
			plan.Selected = append(plan.Selected, item)
		case dueToday:
			plan.Conflicts = append(plan.Conflicts, item)
		default:
			plan.Unfit = append(plan.Unfit, item)
		}
	}
	return plan
}

// isPlanCandidate reports whether a task can be recommended at all, before its timing and
// today's budget are considered.
func isPlanCandidate(task *Task) bool {
	// Legacy routines remain available for editing in Self Care. A routine
	// without a window cannot become an always-actionable recommendation.
	if task.TaskType == TaskTypeSelfCare && !task.hasSelfCareWindow() {
		return false
	}
	hasSteps := slices.ContainsFunc(task.RelatedTasks[RelationKindSubtask], func(step *Task) bool {
		return step.DeletedAt.IsZero()
	})
	blocked := slices.ContainsFunc(task.RelatedTasks[RelationKindBlocked], func(predecessor *Task) bool {
		return predecessor.DeletedAt.IsZero() && !predecessor.Done
	})
	return !task.Done && task.Effort != nil && *task.Effort > 0 && !hasSteps && !blocked
}

// sortPlanCandidates puts tasks in the order the planner offers them: deadlines due today
// first, then priority, then the household chores that have waited longest for their cadence.
func sortPlanCandidates(candidates []*Task, now time.Time) {
	tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	slices.SortFunc(candidates, func(a, b *Task) int {
		aDueToday, bDueToday := deadlineBefore(a, tomorrow), deadlineBefore(b, tomorrow)
		if aDueToday != bDueToday {
			if aDueToday {
				return -1
			}
			return 1
		}
		if aDueToday {
			if order := a.DueDate.Compare(b.DueDate); order != 0 {
				return order
			}
		}
		if order := cmp.Compare(b.Priority, a.Priority); order != 0 {
			return order
		}
		if order := cmp.Compare(householdNeed(b, now), householdNeed(a, now)); order != 0 {
			return order
		}
		if order := a.DoneAt.Compare(b.DoneAt); order != 0 {
			return order
		}
		if order := cmp.Compare(*a.Effort, *b.Effort); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	})
}

// householdNeed compares completed flexible chores against their own cadence.
func householdNeed(task *Task, now time.Time) float64 {
	if task.TaskType != TaskTypeHouseholdChore || task.RepeatMode != TaskRepeatModeFromCurrentDate ||
		task.RepeatAfter <= 0 || task.DoneAt.IsZero() {
		return 0
	}
	elapsed := now.Sub(task.DoneAt).Seconds()
	return max(0, elapsed/float64(task.RepeatAfter)-1)
}

func taskHasPlanningDeadline(task *Task) bool {
	// A repeating household task's legacy due date tracks its next occurrence.
	return !task.DueDate.IsZero() && !(task.TaskType == TaskTypeHouseholdChore && task.isRepeating())
}

func deadlineBefore(task *Task, limit time.Time) bool {
	return taskHasPlanningDeadline(task) && task.DueDate.Before(limit)
}

func taskRecommendation(task *Task) time.Time {
	ready := task.Created
	switch {
	case !task.StartDate.IsZero():
		ready = task.StartDate
	case task.isRepeating() && task.RepeatMode != TaskRepeatModeFromCurrentDate && !task.DueDate.IsZero():
		ready = task.DueDate
	}
	if task.isRepeating() && !task.DoneAt.IsZero() {
		ready = laterDate(ready, nextRecommendation(task, task.DoneAt, ready))
	}
	if task.RecommendAfter != nil {
		ready = laterDate(ready, *task.RecommendAfter)
	}
	return ready
}

func nextRecommendation(task *Task, after, fallback time.Time) time.Time {
	if !task.isRepeating() {
		return fallback
	}
	interval := time.Duration(task.RepeatAfter) * time.Second
	if task.RepeatMode == TaskRepeatModeFromCurrentDate {
		return after.Add(interval)
	}
	anchor := task.StartDate
	if anchor.IsZero() {
		anchor = task.DueDate
	}
	if anchor.IsZero() {
		anchor = task.Created
	}
	if anchor.After(after) {
		return anchor
	}
	if task.RepeatMode == TaskRepeatModeMonth {
		return nextPlanMonth(anchor, after)
	}
	return addRepeatIntervalToTime(after, anchor, interval)
}

func laterDate(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// nextPlanMonth preserves the anchor's day whenever possible and skips missed months in constant time.
func nextPlanMonth(anchor, after time.Time) time.Time {
	after = after.In(anchor.Location())
	month := after.Month()
	next := planDateInMonth(anchor, after.Year(), month)
	if !next.After(after) {
		next = planDateInMonth(anchor, after.Year(), month+1)
	}
	return next
}

func planDateInMonth(anchor time.Time, year int, month time.Month) time.Time {
	lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, anchor.Location()).Day()
	return time.Date(year, month, min(anchor.Day(), lastDay), anchor.Hour(), anchor.Minute(), anchor.Second(), anchor.Nanosecond(), anchor.Location())
}

func (task *Task) hasSelfCareWindow() bool {
	return task.TaskType == TaskTypeSelfCare && !task.StartDate.IsZero() && task.EndDate.After(task.StartDate)
}

// selfCareWindow projects just the current window. It never advances stored
// task dates or records an occurrence for a window that nobody completed.
func selfCareWindow(task *Task, now time.Time) (start, end, next time.Time) {
	start = task.StartDate
	length := task.EndDate.Sub(task.StartDate)
	if !task.isRepeating() {
		return start, task.EndDate, task.EndDate
	}

	if task.RepeatMode == TaskRepeatModeMonth {
		localNow := now.In(start.Location())
		if !now.Before(start) {
			anchor := start
			start = planDateInMonth(anchor, localNow.Year(), localNow.Month())
			if start.After(now) {
				start = planDateInMonth(anchor, localNow.Year(), localNow.Month()-1)
			}
			return start, start.Add(length), nextPlanMonth(anchor, now)
		}
		return start, start.Add(length), nextPlanMonth(start, start)
	}

	interval := time.Duration(task.RepeatAfter) * time.Second
	if task.RepeatMode == TaskRepeatModeFromCurrentDate && !task.DoneAt.IsZero() {
		start = laterDate(start, task.DoneAt.Add(interval))
	} else if !task.DoneAt.IsZero() && !start.After(task.DoneAt) {
		start = addRepeatIntervalToTime(task.DoneAt, start, interval)
	}
	if !now.Before(start) {
		// Find the phase using seconds so a long absence cannot overflow a Duration.
		elapsedSeconds := now.Unix() - start.Unix()
		phase := time.Duration(elapsedSeconds%task.RepeatAfter) * time.Second
		phase += time.Duration(now.Nanosecond() - start.Nanosecond())
		if phase < 0 {
			phase += interval
		}
		start = now.Add(-phase)
	}
	return start, start.Add(length), start.Add(interval)
}
