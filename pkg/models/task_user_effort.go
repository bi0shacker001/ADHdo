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
	"time"

	"code.vikunja.io/api/pkg/web"

	"xorm.io/builder"
	"xorm.io/xorm"
)

// TaskUserEffort is one person's own effort for a task. The task's effort column is the
// shared default, set by whoever sized the task first; everyone else can keep their own
// value here without changing it for others.
type TaskUserEffort struct {
	ID      int64     `xorm:"bigint autoincr not null unique pk" json:"-"`
	TaskID  int64     `xorm:"bigint not null unique(task_user_effort)" json:"-"`
	UserID  int64     `xorm:"bigint not null unique(task_user_effort) index" json:"-"`
	Effort  int       `xorm:"INT not null" json:"-"`
	Created time.Time `xorm:"created not null" json:"-"`
	Updated time.Time `xorm:"updated not null" json:"-"`
}

func (TaskUserEffort) TableName() string {
	return "task_user_efforts"
}

// MyTaskEffort is the effort a person works with for one task.
type MyTaskEffort struct {
	Effort   *int `json:"effort" nullable:"true" doc:"The effort that counts for you: your own value if you set one, otherwise the shared default. Null when nobody has sized the task."`
	Default  *int `json:"default" nullable:"true" doc:"The shared default, set by whoever sized the task first. Null when nobody has sized it."`
	Personal bool `json:"personal" doc:"Whether effort is your own value rather than the shared default."`
	// SetsDefault is true for whoever sized the task first: their changes update the default.
	SetsDefault bool `json:"sets_default" doc:"Whether your changes update the shared default, because you sized the task first."`
}

func personalEffortUserID(a web.Auth) int64 {
	if a == nil {
		return 0
	}
	if _, isLinkShare := a.(*LinkSharing); isLinkShare {
		return 0
	}
	return a.GetID()
}

// personalEfforts returns the account's own effort for each of the given tasks that has one.
func personalEfforts(s *xorm.Session, a web.Auth, taskIDs []int64) (map[int64]int, error) {
	result := make(map[int64]int)
	userID := personalEffortUserID(a)
	if userID == 0 || len(taskIDs) == 0 {
		return result, nil
	}
	var rows []*TaskUserEffort
	if err := s.Where(builder.Eq{"user_id": userID}.And(builder.In("task_id", taskIDs))).Find(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.TaskID] = row.Effort
	}
	return result, nil
}

// ownsSharedEffort reports whether this account's changes update the task's shared effort:
// nobody has sized it yet, the account sized it first, or nobody knows who did.
func ownsSharedEffort(task *Task, userID int64) bool {
	return task.Effort == nil || task.EffortSetBy == 0 || (userID != 0 && task.EffortSetBy == userID)
}

func myTaskEffort(s *xorm.Session, a web.Auth, task *Task) (MyTaskEffort, error) {
	userID := personalEffortUserID(a)
	mine := MyTaskEffort{Default: task.Effort, Effort: task.Effort, SetsDefault: userID != 0 && ownsSharedEffort(task, userID)}
	personal, err := personalEfforts(s, a, []int64{task.ID})
	if err != nil {
		return mine, err
	}
	if effort, ok := personal[task.ID]; ok && task.Effort != nil {
		mine.Effort = Ptr(effort)
		mine.Personal = true
	}
	return mine, nil
}

// ReadMyTaskEffort returns the effort that counts for this account. Requires read access.
func ReadMyTaskEffort(s *xorm.Session, a web.Auth, taskID int64) (MyTaskEffort, error) {
	task := &Task{ID: taskID}
	canRead, _, err := task.CanRead(s, a)
	if err != nil {
		return MyTaskEffort{}, err
	}
	if !canRead {
		return MyTaskEffort{}, ErrGenericForbidden{}
	}
	stored, err := GetTaskByIDSimple(s, taskID)
	if err != nil {
		return MyTaskEffort{}, err
	}
	return myTaskEffort(s, a, &stored)
}

// SetMyTaskEffort sizes a task for this account. On an unsized task the value becomes the
// shared default, and the account that set it keeps changing the default. Anyone else gets
// their own value; sending the default or zero goes back to it. Requires write access.
func SetMyTaskEffort(s *xorm.Session, a web.Auth, taskID int64, effort int) (MyTaskEffort, error) {
	if effort < 0 || effort > maxBreakdownEffort {
		return MyTaskEffort{}, InvalidFieldErrorWithMessage([]string{"effort"}, "Effort must be a whole number from 1 to 20, or 0 to use the shared value.")
	}
	task := &Task{ID: taskID}
	canUpdate, err := task.CanUpdate(s, a)
	if err != nil {
		return MyTaskEffort{}, err
	}
	if !canUpdate {
		return MyTaskEffort{}, ErrGenericForbidden{}
	}
	stored, err := GetTaskByIDSimple(s, taskID)
	if err != nil {
		return MyTaskEffort{}, err
	}
	userID := personalEffortUserID(a)
	clearMine := func() error {
		if userID == 0 {
			return nil
		}
		_, err := s.Where("task_id = ? AND user_id = ?", taskID, userID).Delete(&TaskUserEffort{})
		return err
	}

	switch {
	case ownsSharedEffort(&stored, userID) && (userID != 0 || stored.Effort == nil):
		// Whoever sizes the task first sets the default for everyone, and can change it later.
		if effort > 0 {
			stored.Effort = Ptr(effort)
			stored.EffortSetBy = userID
			if _, err := s.ID(taskID).Cols("effort", "effort_set_by").Update(&Task{Effort: stored.Effort, EffortSetBy: userID}); err != nil {
				return MyTaskEffort{}, err
			}
		}
		if err := clearMine(); err != nil {
			return MyTaskEffort{}, err
		}
	case userID == 0:
		// A link share has no person to keep a value for, and must not change a default someone set.
		return MyTaskEffort{}, ErrGenericForbidden{}
	case effort == 0 || effort == *stored.Effort:
		if err := clearMine(); err != nil {
			return MyTaskEffort{}, err
		}
	default:
		existing := &TaskUserEffort{}
		found, err := s.Where("task_id = ? AND user_id = ?", taskID, userID).Get(existing)
		if err != nil {
			return MyTaskEffort{}, err
		}
		if found {
			existing.Effort = effort
			if _, err := s.ID(existing.ID).Cols("effort").Update(existing); err != nil {
				return MyTaskEffort{}, err
			}
		} else if _, err := s.Insert(&TaskUserEffort{TaskID: taskID, UserID: userID, Effort: effort}); err != nil {
			return MyTaskEffort{}, err
		}
	}
	return myTaskEffort(s, a, &stored)
}

// applyPersonalEfforts swaps each task's shared effort for the account's own value, so the
// planner spends the effort that counts for the person reading the plan.
func applyPersonalEfforts(s *xorm.Session, a web.Auth, tasks []*Task) error {
	ids := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		ids = append(ids, task.ID)
	}
	personal, err := personalEfforts(s, a, ids)
	if err != nil {
		return err
	}
	for _, task := range tasks {
		if effort, ok := personal[task.ID]; ok && task.Effort != nil {
			task.Effort = Ptr(effort)
		}
	}
	return nil
}
