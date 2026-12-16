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
	"testing"

	"code.vikunja.io/api/pkg/db"

	"github.com/stretchr/testify/require"
)

type taskBeforeRoom struct {
	ID        int64 `xorm:"bigint pk"`
	ProjectID int64 `xorm:"bigint index not null"`
	Title     string
}

func (taskBeforeRoom) TableName() string { return "tasks" }

type taskAfterRoom struct {
	ID        int64 `xorm:"bigint pk"`
	ProjectID int64 `xorm:"bigint index not null"`
	Title     string
	Room      *string
}

func (taskAfterRoom) TableName() string { return "tasks" }

func TestTaskRoomMigration(t *testing.T) {
	x, err := db.CreateTestEngine()
	require.NoError(t, err)
	table := taskBeforeRoom{}
	require.NoError(t, x.DropTables(table))
	t.Cleanup(func() { require.NoError(t, x.DropTables(table)) })
	require.NoError(t, x.Sync2(table))
	_, err = x.Insert(&taskBeforeRoom{ID: 9, ProjectID: 3, Title: "Wipe the counters"})
	require.NoError(t, err)

	require.NoError(t, migrateTaskRoom(x))

	var stored taskAfterRoom
	found, err := x.ID(9).Get(&stored)
	require.NoError(t, err)
	require.True(t, found)
	require.Nil(t, stored.Room, "existing tasks start without a room")
}
