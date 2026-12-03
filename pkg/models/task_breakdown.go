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

	"code.vikunja.io/api/pkg/web"
	"xorm.io/xorm"
)

const maxBreakdownEffort = 20

// TaskBreakdownPlan is the explicitly confirmed input. Slice order is execution order.
type TaskBreakdownPlan struct {
	Total int
	Steps []string
}

func (plan TaskBreakdownPlan) tasks() ([]*Task, int, error) {
	if plan.Total < 1 || plan.Total > maxBreakdownEffort {
		return nil, 0, InvalidFieldErrorWithMessage([]string{"total"}, "Choose a whole number from 1 to 20.")
	}
	count := len(plan.Steps)
	if count == 0 || count > plan.Total {
		return nil, 0, InvalidFieldErrorWithMessage([]string{"steps"}, "Include at least one step and allow at least one point per step.")
	}
	if plan.Total%count != 0 {
		return nil, 0, InvalidFieldErrorWithMessage([]string{"total", "steps"}, "Change the total or step count to split the effort evenly.")
	}

	tasks := make([]*Task, 0, count)
	for i, title := range plan.Steps {
		task := &Task{Title: strings.TrimSpace(title)}
		if task.Title == "" {
			return nil, 0, InvalidFieldErrorWithMessage([]string{"steps"}, fmt.Sprintf("Step %d needs a title.", i+1))
		}
		if err := validateTaskLimits(task, nil); err != nil {
			return nil, 0, ErrInvalidTaskInBulkCreation{Index: i, Err: err}
		}
		tasks = append(tasks, task)
	}
	return tasks, plan.Total / count, nil
}

// CreateTaskBreakdown creates native subtasks and an immediate predecessor for each
// step after the first. The caller owns the transaction and must roll back on error.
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
	tasks, effort, err := plan.tasks()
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

	for _, task := range tasks {
		assignEffort(task, effort)
	}
	if err := createTasksInViews(s, locked[parentID].ProjectID, tasks, a, true, true, false, views); err != nil {
		return nil, err
	}
	for i, task := range tasks {
		relation := TaskRelation{TaskID: parentID, OtherTaskID: task.ID, RelationKind: RelationKindSubtask}
		if err := relation.create(s, a, false); err != nil {
			return nil, err
		}
		if i > 0 {
			block := TaskRelation{TaskID: tasks[i-1].ID, OtherTaskID: task.ID, RelationKind: RelationKindBlocking}
			if err := block.create(s, a, false); err != nil {
				return nil, err
			}
		}
	}
	return tasks, nil
}
