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
	"errors"
	"time"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

type healthcareProjectChangeReceipts20261228010500 struct {
	RequestID  string    `xorm:"varchar(32) not null pk"`
	ActorID    int64     `xorm:"bigint not null"`
	ProjectID  int64     `xorm:"bigint not null"`
	OwnerID    int64     `xorm:"bigint not null"`
	ParentID   int64     `xorm:"bigint not null"`
	Operation  string    `xorm:"varchar(8) not null"`
	RecordedAt time.Time `xorm:"not null"`
}

func (healthcareProjectChangeReceipts20261228010500) TableName() string {
	return "healthcare_project_change_receipts"
}

func init() {
	migrations = append(migrations, &xormigrate.Migration{
		ID:          "20261228010500",
		Description: "Record project metadata update receipt in the same transaction",
		Migrate: func(tx *xorm.Engine) error {
			return tx.Sync(healthcareProjectChangeReceipts20261228010500{}) //nolint:forbidigo // new table only
		},
		Rollback: func(tx *xorm.Engine) error {
			n, err := tx.Count(healthcareProjectChangeReceipts20261228010500{})
			if err != nil {
				return err
			}
			if n != 0 {
				return errors.New("refusing to remove nonempty healthcare mutation receipts")
			}
			return tx.DropTables(healthcareProjectChangeReceipts20261228010500{})
		},
	})
}
