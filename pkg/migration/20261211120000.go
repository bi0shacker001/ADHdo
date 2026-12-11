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

package migration

import (
	"time"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

type tasks20261211120000 struct {
	CarryOver bool `xorm:"bool not null default false"`
}

func (tasks20261211120000) TableName() string {
	return "tasks"
}

type taskCompletions20261211120000 struct {
	ID     int64     `xorm:"bigint autoincr not null unique pk"`
	TaskID int64     `xorm:"bigint not null index"`
	UserID int64     `xorm:"bigint not null index"`
	DoneAt time.Time `xorm:"DATETIME not null index"`
}

func (taskCompletions20261211120000) TableName() string {
	return "task_completions"
}

func init() {
	migrations = append(migrations, &xormigrate.Migration{
		ID:          "20261211120000",
		Description: "Add self-care carry-over and a task completion history",
		Migrate:     migrateSelfCareHistory,
		Rollback: func(tx *xorm.Engine) error {
			return tx.DropTables(taskCompletions20261211120000{})
		},
	})
}

func migrateSelfCareHistory(tx *xorm.Engine) error {
	if err := partialSync(tx, tasks20261211120000{}); err != nil {
		return err
	}
	// A brand-new table, so a plain Sync is safe here.
	return tx.Sync(taskCompletions20261211120000{})
}
