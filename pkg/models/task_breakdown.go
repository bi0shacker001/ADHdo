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
	"fmt"
	"strings"

	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"
	"xorm.io/xorm"
)

const maxBreakdownEffort = 20

// TaskBreakdownPlan is the explicitly confirmed input. Slice order is the suggested order;
// only DependsOn makes one step wait for another.
type TaskBreakdownPlan struct {
	Steps   []string
	Efforts []int
	// DependsOn lists, per step, the zero-based indexes of earlier steps it waits for. Optional.
	DependsOn [][]int
	// AssigneeIDs names, per step, who the step goes to. Zero or a missing entry leaves it unassigned.
	AssigneeIDs []int64
}

func (plan TaskBreakdownPlan) tasks() ([]*Task, error) {
	count := len(plan.Steps)
	if count < 1 || count > MaxTasksPerBulkCreation {
		return nil, InvalidFieldErrorWithMessage([]string{"steps"}, fmt.Sprintf("Include between 1 and %d steps.", MaxTasksPerBulkCreation))
	}

	if len(plan.Efforts) != count {
		return nil, InvalidFieldErrorWithMessage([]string{"efforts"}, "Provide one effort for each step.")
	}
	tasks := make([]*Task, 0, count)
	for i, title := range plan.Steps {
		effort := plan.Efforts[i]
		if effort < 1 || effort > maxBreakdownEffort {
			return nil, InvalidFieldErrorWithMessage([]string{"efforts"}, fmt.Sprintf("Choose a whole number from 1 to 20 for step %d.", i+1))
		}
		task := &Task{Title: strings.TrimSpace(title)}
		if task.Title == "" {
			return nil, InvalidFieldErrorWithMessage([]string{"steps"}, fmt.Sprintf("Step %d needs a title.", i+1))
		}
		if err := validateTaskLimits(task, nil); err != nil {
			return nil, ErrInvalidTaskInBulkCreation{Index: i, Err: err}
		}
		if i < len(plan.DependsOn) {
			seen := map[int]bool{}
			for _, dependency := range plan.DependsOn[i] {
				// Only earlier steps can be waited for, which also rules out loops.
				if dependency < 0 || dependency >= i || seen[dependency] {
					return nil, InvalidFieldErrorWithMessage([]string{"depends_on"}, fmt.Sprintf("Step %d can only depend on earlier steps, each once.", i+1))
				}
				seen[dependency] = true
			}
		}
		if i < len(plan.AssigneeIDs) && plan.AssigneeIDs[i] > 0 {
			task.Assignees = []*user.User{{ID: plan.AssigneeIDs[i]}}
		}
		tasks = append(tasks, task)
	}
	return tasks, nil
}

// CreateTaskBreakdown creates native subtasks, a blocking relation for each dependency
// the plan names, and an assignee for each step that goes to someone. The caller owns the transaction and must roll back on error.
// assignEffort sets the scheduler-owned effort field on a new task before insertion.
func CreateTaskBreakdown(s *xorm.Session, a web.Auth, parentID int64, plan TaskBreakdownPlan, assignEffort func(*Task, int)) ([]*Task, error) {
	parent := &Task{ID: parentID}
	allowed, err := parent.CanUpdate(s, a)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrGenericForbidden{}
	}
	tasks, err := plan.tasks()
	if err != nil {
		return nil, err
	}
	locked, views, err := lockViewsAndTasksForWrite(s, a, []int64{parentID})
	if err != nil {
		return nil, err
	}
	if locked[parentID].Done {
		return nil, InvalidFieldErrorWithMessage([]string{"parent"}, "Reopen the task before breaking it down.")
	}
	// Serialize repeated confirmations with the parent-row lock. Existing native
	// subtasks may be a manually managed plan and should never be replaced.
	exists, err := lockingSession(s).Exist(&TaskRelation{TaskID: parentID, RelationKind: RelationKindSubtask})
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, InvalidFieldErrorWithMessage([]string{"parent"}, "This task already has subtasks.")
	}

	for i, task := range tasks {
		task.TaskType = locked[parentID].TaskType
		assignEffort(task, plan.Efforts[i])
	}
	if err := createTasksInViews(s, locked[parentID].ProjectID, tasks, a, true, true, false, views); err != nil {
		return nil, err
	}
	for i, task := range tasks {
		relation := TaskRelation{TaskID: parentID, OtherTaskID: task.ID, RelationKind: RelationKindSubtask}
		if err := relation.create(s, a, false); err != nil {
			return nil, err
		}
		if i >= len(plan.DependsOn) {
			continue
		}
		for _, dependency := range plan.DependsOn[i] {
			block := TaskRelation{TaskID: tasks[dependency].ID, OtherTaskID: task.ID, RelationKind: RelationKindBlocking}
			if err := block.create(s, a, false); err != nil {
				return nil, err
			}
		}
	}
	return tasks, nil
}

// TaskBreakdownEffort reads the current sum of visible leaf efforts beneath an
// existing parent. The bool reports whether it has any visible live subtasks.
// effortOf reads the scheduler-owned estimate. Missing estimates contribute zero.
func TaskBreakdownEffort(s *xorm.Session, a web.Auth, parentID int64, effortOf func(*Task) int) (int64, bool, error) {
	parent := &Task{ID: parentID}
	canRead, _, err := parent.CanRead(s, a)
	if err != nil || !canRead {
		if err == nil {
			err = ErrGenericForbidden{}
		}
		return 0, false, err
	}

	var total int64
	hasSteps := false
	seen := map[int64]bool{parentID: true}
	pending := []*Task{parent}
	for len(pending) > 0 {
		task := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		task.RelatedTasks = make(RelatedTaskMap)
		if err := addRelatedTasksToTasks(s, []int64{task.ID}, map[int64]*Task{task.ID: task}, a); err != nil {
			return 0, false, err
		}

		hasChildren := false
		for _, child := range task.RelatedTasks[RelationKindSubtask] {
			if !child.DeletedAt.IsZero() {
				continue
			}
			hasChildren = true
			if !seen[child.ID] {
				seen[child.ID] = true
				pending = append(pending, child)
			}
		}
		if task.ID == parentID {
			hasSteps = hasChildren
		} else if !hasChildren {
			total += int64(effortOf(task))
		}
	}
	return total, hasSteps, nil
}
