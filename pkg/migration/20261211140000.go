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

type taskUserEfforts20261211140000 struct {
	ID      int64     `xorm:"bigint autoincr not null unique pk"`
	TaskID  int64     `xorm:"bigint not null unique(task_user_effort)"`
	UserID  int64     `xorm:"bigint not null unique(task_user_effort) index"`
	Effort  int       `xorm:"INT not null"`
	Created time.Time `xorm:"created not null"`
	Updated time.Time `xorm:"updated not null"`
}

func (taskUserEfforts20261211140000) TableName() string {
	return "task_user_efforts"
}

type tasks20261211140000 struct {
	EffortSetBy int64 `xorm:"bigint not null default 0"`
}

func (tasks20261211140000) TableName() string {
	return "tasks"
}

func init() {
	migrations = append(migrations, &xormigrate.Migration{
		ID:          "20261211140000",
		Description: "Keep each person's own effort for a task",
		Migrate: func(tx *xorm.Engine) error {
			if err := partialSync(tx, tasks20261211140000{}); err != nil {
				return err
			}
			// A brand-new table, so a plain Sync is safe here.
			return tx.Sync(taskUserEfforts20261211140000{})
		},
		Rollback: func(tx *xorm.Engine) error {
			return tx.DropTables(taskUserEfforts20261211140000{})
		},
	})
}
