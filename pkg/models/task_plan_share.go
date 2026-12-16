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
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"time"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/builder"
	"xorm.io/xorm"
)

// defaultDayBudget matches the app's budget for a person who never chose one.
const defaultDayBudget int64 = 3

// planOwnership records how each planned task relates to the person asking.
type planOwnership struct {
	// claimable tasks have nobody assigned yet.
	claimable map[int64]bool
	// sharedToday chores are this person's share of today's unclaimed household chores.
	sharedToday map[int64]bool
}

// keepTasksForPerson removes tasks that belong to someone else, and splits each shared
// project's unclaimed household chores among the people who can do them, so that every
// person sees only their own share. It must run before personal efforts replace each
// task's shared default, because every person has to compute the same split.
func keepTasksForPerson(s *xorm.Session, a web.Auth, tasks []*Task, now time.Time) ([]*Task, planOwnership, error) {
	own := planOwnership{claimable: map[int64]bool{}, sharedToday: map[int64]bool{}}
	viewerID := personalEffortUserID(a)
	if viewerID == 0 || len(tasks) == 0 {
		// Link shares cannot be assigned or claim anything, so they keep the whole list.
		return tasks, own, nil
	}

	ids := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	rows, err := getRawTaskAssigneesForTasks(s, ids)
	if err != nil {
		return nil, own, err
	}
	assignees := make(map[int64][]int64, len(rows))
	for _, row := range rows {
		assignees[row.TaskID] = append(assignees[row.TaskID], row.ID)
	}

	// Someone else's task is theirs to see and be reminded about. Their tasks still count
	// against their room when chores are split, so keep the whole list for that.
	all := slices.Clone(tasks)
	tasks = slices.DeleteFunc(tasks, func(task *Task) bool {
		people := assignees[task.ID]
		return len(people) > 0 && !slices.Contains(people, viewerID)
	})

	byProject := make(map[int64][]*Task)
	projectOrder := make([]int64, 0)
	for _, task := range tasks {
		if len(assignees[task.ID]) == 0 {
			own.claimable[task.ID] = true
		}
		if task.TaskType != TaskTypeHouseholdChore {
			continue
		}
		if _, seen := byProject[task.ProjectID]; !seen {
			projectOrder = append(projectOrder, task.ProjectID)
		}
		byProject[task.ProjectID] = append(byProject[task.ProjectID], task)
	}

	household := newHouseholdBudgets(s, now)
	drop := make(map[int64]bool)
	for _, projectID := range projectOrder {
		chores := make([]*Task, 0)
		for _, task := range byProject[projectID] {
			if len(assignees[task.ID]) == 0 && readyForPlan(task, now) {
				chores = append(chores, task)
			}
		}
		split, err := splitProjectChores(s, household, projectID, chores, all, assignees, viewerID, now)
		if err != nil {
			return nil, own, err
		}
		if split == nil {
			continue
		}
		for _, task := range chores {
			if split[task.ID] == viewerID {
				own.sharedToday[task.ID] = true
			} else {
				drop[task.ID] = true
			}
		}
	}

	tasks = slices.DeleteFunc(tasks, func(task *Task) bool { return drop[task.ID] })
	return tasks, own, nil
}

// readyForPlan reports whether a task could be suggested now.
func readyForPlan(task *Task, now time.Time) bool {
	return isPlanCandidate(task) && !taskRecommendation(task).After(now)
}

// splitProjectChores splits one project's ready, unclaimed chores among the people who can
// do them. It returns nil when the project isn't shared, or the viewer isn't one of them.
func splitProjectChores(
	s *xorm.Session,
	household *householdBudgets,
	projectID int64,
	chores, all []*Task,
	assignees map[int64][]int64,
	viewerID int64,
	now time.Time,
) (map[int64]int64, error) {
	if len(chores) == 0 {
		return nil, nil
	}
	members, err := household.members(projectID)
	if err != nil {
		return nil, err
	}
	if len(members) < 2 || !slices.Contains(members, viewerID) {
		return nil, nil
	}

	// Ready tasks each person already holds in this project count against their room.
	held := make([]*Task, 0)
	for _, task := range all {
		if task.ProjectID == projectID && task.TaskType != TaskTypeSelfCare && len(assignees[task.ID]) > 0 && readyForPlan(task, now) {
			held = append(held, task)
		}
	}
	allTaskIDs := make([]int64, 0, len(chores)+len(held))
	for _, task := range append(slices.Clone(chores), held...) {
		allTaskIDs = append(allTaskIDs, task.ID)
	}
	overrides, err := memberEfforts(s, allTaskIDs, members)
	if err != nil {
		return nil, err
	}
	effortFor := func(task *Task, member int64) int64 {
		if effort, ok := overrides[member][task.ID]; ok {
			return int64(effort)
		}
		return int64(*task.Effort)
	}

	room := make(map[int64]int64, len(members))
	load := make(map[int64]int64, len(members))
	for _, member := range members {
		if room[member], err = household.room(member); err != nil {
			return nil, err
		}
	}
	for _, task := range held {
		for _, member := range assignees[task.ID] {
			if _, isMember := room[member]; isMember {
				load[member] += effortFor(task, member)
			}
		}
	}

	sortPlanCandidates(chores, now)
	return splitHouseholdChores(chores, members, room, load, effortFor), nil
}

// splitHouseholdChores gives each chore, in order, to the person with the most room left for
// it relative to their budget. A chore nobody has room for goes to whoever has the most room
// left, so it stays visible to someone. Ties go to the lower user id, so every person
// computes the same split.
func splitHouseholdChores(chores []*Task, members []int64, room, load map[int64]int64, effortFor func(*Task, int64) int64) map[int64]int64 {
	people := slices.Clone(members)
	slices.Sort(people)
	result := make(map[int64]int64, len(chores))
	for _, task := range chores {
		best := int64(0)
		var bestAfter, bestRoom int64
		for _, member := range people {
			after := load[member] + effortFor(task, member)
			if after > room[member] {
				continue
			}
			// Lower after/room is better; compare by cross-multiplying to stay exact.
			if best == 0 || after*bestRoom < bestAfter*room[member] {
				best, bestAfter, bestRoom = member, after, room[member]
			}
		}
		if best == 0 {
			var mostLeft int64 = math.MinInt64
			for _, member := range people {
				if left := room[member] - load[member]; left > mostLeft {
					best, mostLeft = member, left
				}
			}
		}
		load[best] += effortFor(task, best)
		result[task.ID] = best
	}
	return result
}

// memberEfforts returns each person's own effort for the given tasks, where they set one.
func memberEfforts(s *xorm.Session, taskIDs, members []int64) (map[int64]map[int64]int, error) {
	result := make(map[int64]map[int64]int, len(members))
	if len(taskIDs) == 0 || len(members) == 0 {
		return result, nil
	}
	var rows []*TaskUserEffort
	if err := s.Where(builder.In("task_id", taskIDs).And(builder.In("user_id", members))).Find(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if result[row.UserID] == nil {
			result[row.UserID] = make(map[int64]int)
		}
		result[row.UserID][row.TaskID] = row.Effort
	}
	return result, nil
}

// householdBudgets caches who can do a project's chores and how much room each person has
// left today, so a plan touching several shared projects reads each person once.
type householdBudgets struct {
	s       *xorm.Session
	now     time.Time
	byProj  map[int64][]int64
	people  map[int64]*user.User
	roomFor map[int64]int64
}

func newHouseholdBudgets(s *xorm.Session, now time.Time) *householdBudgets {
	return &householdBudgets{
		s:       s,
		now:     now,
		byProj:  map[int64][]int64{},
		people:  map[int64]*user.User{},
		roomFor: map[int64]int64{},
	}
}

// members returns the active, human accounts that can write to the project.
func (h *householdBudgets) members(projectID int64) ([]int64, error) {
	if members, ok := h.byProj[projectID]; ok {
		return members, nil
	}
	ids, err := getUserIDsWithProjectAccess(h.s, projectID)
	if err != nil {
		return nil, err
	}
	loaded, err := user.GetUsersByIDs(h.s, ids)
	if err != nil {
		return nil, err
	}
	members := make([]int64, 0, len(loaded))
	for _, id := range ids {
		u := loaded[id]
		if u == nil || u.Status != user.StatusActive || u.IsBot() || slices.Contains(members, id) {
			continue
		}
		canWrite, err := (&Project{ID: projectID}).CanWrite(h.s, u)
		if err != nil {
			return nil, err
		}
		if canWrite {
			members = append(members, id)
			h.people[id] = u
		}
	}
	slices.Sort(members)
	h.byProj[projectID] = members
	return members, nil
}

// room is what is left of the person's budget for today, in their own time zone.
func (h *householdBudgets) room(userID int64) (int64, error) {
	if left, ok := h.roomFor[userID]; ok {
		return left, nil
	}
	u := h.people[userID]
	zone := config.GetTimeZone()
	if u != nil && u.Timezone != "" {
		if loaded, err := time.LoadLocation(u.Timezone); err == nil {
			zone = loaded
		}
	}
	localNow := h.now.In(zone)
	var settings interface{}
	if u != nil {
		settings = u.FrontendSettings
	}
	done, err := effortDoneToday(h.s, &user.User{ID: userID}, localNow)
	if err != nil {
		return 0, err
	}
	left := max(0, dayBudgetFromSettings(settings, localNow)-done)
	h.roomFor[userID] = left
	return left, nil
}

type budgetSettings struct {
	EffortBudgets     map[string]json.RawMessage `json:"effort_budgets"`
	EffortBudgetToday *struct {
		Date   string          `json:"date"`
		Budget json.RawMessage `json:"budget"`
	} `json:"effort_budget_today"`
}

// dayBudgetFromSettings mirrors the app's own rule: a change made for today wins, then the
// person's budget for this weekday, then the default. A change from an earlier day is ignored.
func dayBudgetFromSettings(settings interface{}, localNow time.Time) int64 {
	var parsed budgetSettings
	switch value := settings.(type) {
	case nil:
		return defaultDayBudget
	case string:
		if json.Unmarshal([]byte(value), &parsed) != nil {
			return defaultDayBudget
		}
	case []byte:
		if json.Unmarshal(value, &parsed) != nil {
			return defaultDayBudget
		}
	default:
		raw, err := json.Marshal(value)
		if err != nil || json.Unmarshal(raw, &parsed) != nil {
			return defaultDayBudget
		}
	}
	if today := parsed.EffortBudgetToday; today != nil && today.Date == localNow.Format(time.DateOnly) {
		if budget, ok := validBudget(today.Budget); ok {
			return budget
		}
	}
	if budget, ok := validBudget(parsed.EffortBudgets[strconv.Itoa(int(localNow.Weekday()))]); ok {
		return budget
	}
	return defaultDayBudget
}

func validBudget(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var value float64
	if json.Unmarshal(raw, &value) != nil || value < 0 || value != math.Trunc(value) || value > 1<<53 {
		return 0, false
	}
	return int64(value), true
}

// markOwnership flags each planned item as claimable or as today's share of a chore.
func markOwnership(plan *TaskPlan, own planOwnership) {
	for _, items := range [][]TaskPlanItem{plan.Selected, plan.Conflicts, plan.Unfit} {
		for i := range items {
			items[i].Claimable = own.claimable[items[i].ID]
			items[i].SharedToday = own.sharedToday[items[i].ID]
		}
	}
}
