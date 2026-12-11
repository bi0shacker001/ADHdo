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

	"xorm.io/xorm"
)

// TaskCompletion records one time a task was marked done. Repeating tasks reopen
// after each completion, so this is their only history of when they were done.
type TaskCompletion struct {
	ID     int64     `xorm:"bigint autoincr not null unique pk" json:"id" readOnly:"true" doc:"The unique completion id."`
	TaskID int64     `xorm:"bigint not null index" json:"task_id" readOnly:"true" doc:"The task that was completed."`
	UserID int64     `xorm:"bigint not null index" json:"user_id" readOnly:"true" doc:"The account that marked the task done. Zero for link shares."`
	DoneAt time.Time `xorm:"DATETIME not null index" json:"done_at" readOnly:"true" doc:"When the task was marked done."`
}

func (TaskCompletion) TableName() string {
	return "task_completions"
}

func recordTaskCompletion(s *xorm.Session, taskID int64, a web.Auth, doneAt time.Time) error {
	completion := &TaskCompletion{TaskID: taskID, DoneAt: doneAt}
	if a != nil {
		if _, isLinkShare := a.(*LinkSharing); !isLinkShare {
			completion.UserID = a.GetID()
		}
	}
	_, err := s.Insert(completion)
	return err
}

// MaxTaskCompletionHistory caps how many completions are returned for one task.
const MaxTaskCompletionHistory = 50

// ListTaskCompletions returns the task's most recent completions, newest first.
// The caller must already have checked that the account can read the task.
func ListTaskCompletions(s *xorm.Session, taskID int64) ([]*TaskCompletion, error) {
	completions := make([]*TaskCompletion, 0)
	err := s.Where("task_id = ?", taskID).Desc("done_at", "id").Limit(MaxTaskCompletionHistory).Find(&completions)
	return completions, err
}
