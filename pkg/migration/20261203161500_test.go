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
	"slices"
	"testing"

	"code.vikunja.io/api/pkg/db"

	"github.com/stretchr/testify/require"
	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm/schemas"
)

type projectBeforeFunctionalAreas struct {
	ID    int64  `xorm:"bigint autoincr not null unique pk"`
	Title string `xorm:"varchar(250) not null"`
}

func (projectBeforeFunctionalAreas) TableName() string { return "projects" }

type taskBeforeTaskType struct {
	ID        int64  `xorm:"bigint autoincr not null unique pk"`
	Title     string `xorm:"text not null"`
	ProjectID int64  `xorm:"bigint not null unique(project_index)"`
	Index     int64  `xorm:"bigint not null unique(project_index)"`
}

func (taskBeforeTaskType) TableName() string { return "tasks" }

func TestFunctionalAreaMigrationKeepsNativeRows(t *testing.T) {
	x, err := db.CreateTestEngine()
	require.NoError(t, err)
	tables := []any{projectBeforeFunctionalAreas{}, taskBeforeTaskType{}}
	t.Cleanup(func() { require.NoError(t, x.DropTables(tables...)) })
	require.NoError(t, x.DropTables(tables...))
	require.NoError(t, x.Sync2(tables...))

	project := projectBeforeFunctionalAreas{ID: 42, Title: "Existing project"}
	task := taskBeforeTaskType{ID: 51, Title: "Existing task", ProjectID: 42, Index: 3}
	_, err = x.Insert(&project, &task)
	require.NoError(t, err)

	tableMetas := func() map[string]*schemas.Table {
		metas, err := x.DBMetas()
		require.NoError(t, err)
		tables := make(map[string]*schemas.Table, len(metas))
		for _, table := range metas {
			tables[table.Name] = table
		}
		require.Contains(t, tables, "projects")
		require.Contains(t, tables, "tasks")
		return tables
	}
	before := tableMetas()
	i := slices.IndexFunc(migrations, func(m *xormigrate.Migration) bool { return m.ID == "20261203161500" })
	require.NotEqual(t, -1, i)
	require.NoError(t, migrations[i].Migrate(x))

	after := tableMetas()
	for _, name := range []string{"projects", "tasks"} {
		for _, column := range before[name].ColumnsSeq() {
			require.NotNil(t, after[name].GetColumn(column), name+"."+column)
		}
		require.Equal(t, before[name].Indexes, after[name].Indexes)
	}

	projectRow := struct {
		Title          string
		AreaVisibility string
	}{}
	found, err := x.Table("projects").Where("id = ?", project.ID).Get(&projectRow)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, project.Title, projectRow.Title)
	require.Empty(t, projectRow.AreaVisibility)

	taskRow := struct {
		Title     string
		ProjectID int64
		Index     int64
		TaskType  string
	}{}
	found, err = x.Table("tasks").Where("id = ?", task.ID).Get(&taskRow)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, task.Title, taskRow.Title)
	require.Equal(t, task.ProjectID, taskRow.ProjectID)
	require.Equal(t, task.Index, taskRow.Index)
	require.Equal(t, "ordinary", taskRow.TaskType)
}
