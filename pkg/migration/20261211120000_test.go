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
	"xorm.io/xorm/schemas"
)

type taskBeforeSelfCareHistory struct {
	ID        int64 `xorm:"bigint pk"`
	ProjectID int64 `xorm:"bigint index not null"`
	Title     string
}

func (taskBeforeSelfCareHistory) TableName() string { return "tasks" }

type taskAfterSelfCareHistory struct {
	ID        int64 `xorm:"bigint pk"`
	ProjectID int64 `xorm:"bigint index not null"`
	Title     string
	CarryOver bool
}

func (taskAfterSelfCareHistory) TableName() string { return "tasks" }

func TestSelfCareHistoryMigration(t *testing.T) {
	x, err := db.CreateTestEngine()
	require.NoError(t, err)
	table := taskBeforeSelfCareHistory{}
	require.NoError(t, x.DropTables(table, taskCompletions20261211120000{}))
	t.Cleanup(func() { require.NoError(t, x.DropTables(table, taskCompletions20261211120000{})) })
	require.NoError(t, x.Sync2(table))
	_, err = x.Insert(&taskBeforeSelfCareHistory{ID: 7, ProjectID: 3, Title: "Existing routine"})
	require.NoError(t, err)
	tableNamed := func(name string) *schemas.Table {
		t.Helper()
		tables, err := x.DBMetas()
		require.NoError(t, err)
		for _, meta := range tables {
			if meta.Name == name {
				return meta
			}
		}
		return nil
	}
	before := tableNamed("tasks")
	require.NotNil(t, before)

	require.NoError(t, migrateSelfCareHistory(x))

	after := tableNamed("tasks")
	require.Equal(t, before.Indexes, after.Indexes)
	for _, column := range before.ColumnsSeq() {
		require.NotNil(t, after.GetColumn(column))
	}
	var stored taskAfterSelfCareHistory
	found, err := x.ID(7).Get(&stored)
	require.NoError(t, err)
	require.True(t, found)
	require.False(t, stored.CarryOver, "existing routines keep expiring missed windows")
	require.NotNil(t, tableNamed("task_completions"))
}
