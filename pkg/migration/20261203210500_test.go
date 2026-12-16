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
	"time"

	"code.vikunja.io/api/pkg/db"

	"github.com/stretchr/testify/require"
	"xorm.io/xorm/schemas"
)

type taskBeforePlanning struct {
	ID        int64 `xorm:"bigint pk"`
	ProjectID int64 `xorm:"bigint index not null"`
	Title     string
}

func (taskBeforePlanning) TableName() string { return "tasks" }

type taskAfterPlanning struct {
	ID             int64 `xorm:"bigint pk"`
	ProjectID      int64 `xorm:"bigint index not null"`
	Title          string
	Effort         *int
	RecommendAfter *time.Time
}

func (taskAfterPlanning) TableName() string { return "tasks" }

func TestTaskPlanningFieldsMigration(t *testing.T) {
	x, err := db.CreateTestEngine()
	require.NoError(t, err)
	table := taskBeforePlanning{}
	require.NoError(t, x.DropTables(table))
	t.Cleanup(func() { require.NoError(t, x.DropTables(table)) })
	require.NoError(t, x.Sync2(table))
	_, err = x.Insert(&taskBeforePlanning{ID: 7, ProjectID: 3, Title: "Existing task"})
	require.NoError(t, err)
	taskTable := func() *schemas.Table {
		t.Helper()
		tables, err := x.DBMetas()
		require.NoError(t, err)
		for _, meta := range tables {
			if meta.Name == "tasks" {
				return meta
			}
		}
		t.Fatal("tasks table not found")
		return nil
	}
	before := taskTable()

	require.NoError(t, migrateTaskPlanningFields(x))

	after := taskTable()
	require.Equal(t, before.Indexes, after.Indexes)
	for _, column := range before.ColumnsSeq() {
		require.NotNil(t, after.GetColumn(column))
	}
	var stored taskAfterPlanning
	found, err := x.ID(7).Get(&stored)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, int64(3), stored.ProjectID)
	require.Equal(t, "Existing task", stored.Title)
	require.Nil(t, stored.Effort)
	require.Nil(t, stored.RecommendAfter)
}
