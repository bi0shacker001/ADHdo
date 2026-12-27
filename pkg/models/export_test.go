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
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/notifications"
	"code.vikunja.io/api/pkg/user"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetUserDataExportStatus(t *testing.T) {
	t.Run("no export", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()
		status, err := GetUserDataExportStatus(s, &user.User{ID: 15})
		require.NoError(t, err)
		assert.Nil(t, status)
	})

	t.Run("expired export is hidden", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()
		status, err := GetUserDataExportStatus(s, &user.User{ID: 1, ExportFileID: 1})
		require.NoError(t, err)
		assert.Nil(t, status)
		_, err = GetUserDataExportFile(s, &user.User{ID: 1, ExportFileID: 1})
		require.Error(t, err)
	})

	t.Run("export points at a missing file", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		// A dangling ExportFileID must read as "no export" rather than erroring,
		// matching the download path which 404s the same case.
		s := db.NewSession()
		defer s.Close()
		status, err := GetUserDataExportStatus(s, &user.User{ID: 15, ExportFileID: 9999})
		require.NoError(t, err)
		assert.Nil(t, status)
	})
}

func TestCleanupOldUserExports(t *testing.T) {
	t.Run("keeps fresh exports", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		fresh := &files.File{Name: "fresh", Size: 100, Created: time.Now(), CreatedByID: 2}
		_, err := s.Insert(fresh)
		require.NoError(t, err)

		// File 1 from the fixtures is from 2019 and therefore expired.
		_, err = s.ID(1).Cols("export_file_id").Update(&user.User{ExportFileID: 1})
		require.NoError(t, err)
		_, err = s.ID(2).Cols("export_file_id").Update(&user.User{ExportFileID: fresh.ID})
		require.NoError(t, err)
		require.NoError(t, s.Commit())

		cleanupOldUserExports()

		db.AssertMissing(t, "users", map[string]interface{}{"id": 1, "export_file_id": 1})
		db.AssertMissing(t, "files", map[string]interface{}{"id": 1})
		db.AssertExists(t, "users", map[string]interface{}{"id": 2, "export_file_id": fresh.ID}, false)
		db.AssertExists(t, "files", map[string]interface{}{"id": fresh.ID}, false)
	})
}

func handleUserDataExport(t *testing.T, u *user.User) error {
	payload, err := json.Marshal(&UserDataExportRequestedEvent{User: u})
	require.NoError(t, err)
	return (&HandleUserDataExport{}).Handle(message.NewMessage("test", payload))
}

func assertBlobMissing(t *testing.T, id int64) {
	_, err := files.FileStat(&files.File{ID: id})
	assert.True(t, os.IsNotExist(err), "blob %d should be gone, stat err: %v", id, err)
}

// GHSA-7gmh-4fw6-8xc5
func TestHandleUserDataExport(t *testing.T) {
	t.Run("removes the previous export", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		files.InitTestFileFixtures(t)
		notifications.Fake()
		t.Cleanup(notifications.Unfake)

		s := db.NewSession()
		_, err := s.ID(4).Cols("export_file_id").Update(&user.User{ExportFileID: 1})
		require.NoError(t, err)
		u, err := user.GetUserByID(s, 4)
		require.NoError(t, err)
		require.NoError(t, s.Commit())
		_ = s.Close()

		require.NoError(t, handleUserDataExport(t, u))

		db.AssertMissing(t, "users", map[string]interface{}{"id": 4, "export_file_id": 1})
		db.AssertMissing(t, "files", map[string]interface{}{"id": 1})
		assertBlobMissing(t, 1)
	})
	t.Run("removes the new blob when the export fails", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		// Empty storage, so any blob found below is the failed export's.
		files.InitTestFileHandler()
		t.Cleanup(func() { files.InitTestFileFixtures(t) })

		// Notifying a user that doesn't exist fails after the blob was stored.
		err := handleUserDataExport(t, &user.User{ID: 9999, Username: "ghost"})
		require.Error(t, err)

		// Ids aren't reused on every db, so a probe bounds the id the export got.
		s := db.NewSession()
		defer s.Close()
		probe, err := files.CreateWithSession(s, bytes.NewReader([]byte("probe")), "probe", 5, &user.User{ID: 1})
		require.NoError(t, err)
		for id := int64(1); id < probe.ID; id++ {
			assertBlobMissing(t, id)
		}
	})
}

func TestReplaceExportFileID(t *testing.T) {
	t.Run("replaces a missing export", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		require.NoError(t, replaceExportFileID(s, 15, 0, 2))
		require.NoError(t, s.Commit())
		db.AssertExists(t, "users", map[string]interface{}{"id": 15, "export_file_id": 2}, false)
	})
	t.Run("replaces the expected export", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		require.NoError(t, replaceExportFileID(s, 1, 1, 2))
		require.NoError(t, s.Commit())
		db.AssertExists(t, "users", map[string]interface{}{"id": 1, "export_file_id": 2}, false)
	})
	t.Run("keeps a pointer that changed since it was read", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		require.Error(t, replaceExportFileID(s, 1, 3, 2))
		require.NoError(t, s.Commit())
		db.AssertExists(t, "users", map[string]interface{}{"id": 1, "export_file_id": 1}, false)
	})
}

func TestPersonalExportKeepsSelfCarePrivate(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	files.InitTestFileFixtures(t)
	notifications.Fake()
	t.Cleanup(notifications.Unfake)

	s := db.NewSession()
	defer s.Close()
	accounts := make([]*user.User, 2)
	privateAreas := make([]Project, len(accounts))
	routines := make([]Task, len(accounts))
	privateFiles := make([]*files.File, len(accounts))
	orphanAttachments := make([]TaskAttachment, len(accounts))
	recommendAfter := time.Date(2026, time.December, 9, 14, 0, 0, 0, time.UTC)
	for i := range accounts {
		account, err := user.GetUserByID(s, int64(i+1))
		require.NoError(t, err)
		accounts[i] = account

		title := []string{"Synthetic private area A", "Synthetic private area B"}[i]
		privateAreas[i] = Project{Title: title, OwnerID: account.ID, AreaVisibility: AreaVisibilityPrivate}
		require.NoError(t, CreateProject(s, &privateAreas[i], account, false, false))

		effort := 2 + i
		routines[i] = Task{
			Title:          title + " routine",
			ProjectID:      privateAreas[i].ID,
			CreatedByID:    account.ID,
			TaskType:       TaskTypeSelfCare,
			Effort:         &effort,
			RecommendAfter: &recommendAfter,
			RepeatAfter:    86400,
		}
		_, err = s.Insert(&routines[i])
		require.NoError(t, err)

		file, err := files.CreateWithSession(s, bytes.NewReader([]byte(title)), title+".txt", uint64(len(title)), account)
		require.NoError(t, err)
		privateFiles[i] = file
		_, err = s.Insert(&TaskAttachment{TaskID: routines[i].ID, FileID: file.ID, CreatedByID: account.ID})
		require.NoError(t, err)
		orphanAttachments[i] = TaskAttachment{TaskID: routines[i].ID, FileID: 9999, CreatedByID: account.ID}
		_, err = s.Insert(&orphanAttachments[i])
		require.NoError(t, err)
	}

	shared := Project{Title: "Synthetic shared household", OwnerID: accounts[0].ID, AreaVisibility: AreaVisibilityProject}
	require.NoError(t, CreateProject(s, &shared, accounts[0], false, false))
	_, err := s.Insert(&ProjectUser{ProjectID: shared.ID, UserID: accounts[1].ID, Permission: PermissionWrite})
	require.NoError(t, err)
	chore := Task{Title: "Synthetic household task", ProjectID: shared.ID, CreatedByID: accounts[1].ID, TaskType: TaskTypeHouseholdChore}
	_, err = s.Insert(&chore)
	require.NoError(t, err)
	require.NoError(t, s.Commit())

	for i, account := range accounts {
		require.NoError(t, handleUserDataExport(t, account))
		metadata := db.NewReadSession()
		exporter, err := user.GetUserByID(metadata, account.ID)
		require.NoError(t, err)
		archive, err := GetUserDataExportFile(metadata, exporter)
		metadata.Close()
		require.NoError(t, err)
		require.NoError(t, OpenUserDataExportFile(archive))
		contents, err := io.ReadAll(archive.File)
		require.NoError(t, archive.File.Close())
		require.NoError(t, err)

		reader, err := zip.NewReader(bytes.NewReader(contents), int64(len(contents)))
		require.NoError(t, err)
		data, err := reader.Open("data.json")
		require.NoError(t, err)
		var exported []ProjectWithTasksAndBuckets
		err = json.NewDecoder(data).Decode(&exported)
		require.NoError(t, data.Close())
		require.NoError(t, err)

		projects := make(map[int64]*ProjectWithTasksAndBuckets)
		tasks := make(map[int64]*TaskWithComments)
		for j := range exported {
			project := &exported[j]
			projects[project.ID] = project
			for _, task := range project.Tasks {
				tasks[task.ID] = task
			}
		}
		assert.NotContains(t, projects, privateAreas[1-i].ID)
		assert.NotContains(t, tasks, routines[1-i].ID)
		require.Contains(t, projects, privateAreas[i].ID)
		assert.Equal(t, AreaVisibilityPrivate, projects[privateAreas[i].ID].AreaVisibility)
		require.Contains(t, tasks, routines[i].ID)
		routine := tasks[routines[i].ID]
		assert.Equal(t, TaskTypeSelfCare, routine.TaskType)
		require.NotNil(t, routine.Effort)
		assert.Equal(t, *routines[i].Effort, *routine.Effort)
		require.NotNil(t, routine.RecommendAfter)
		assert.True(t, routine.RecommendAfter.Equal(recommendAfter))
		assert.EqualValues(t, 86400, routine.RepeatAfter)
		require.Len(t, routine.Attachments, 1)
		require.NotNil(t, routine.Attachments[0].File)
		assert.Equal(t, privateFiles[i].ID, routine.Attachments[0].File.ID)
		attachment, err := reader.Open("files/" + strconv.FormatInt(privateFiles[i].ID, 10))
		require.NoError(t, err)
		payload, err := io.ReadAll(attachment)
		require.NoError(t, attachment.Close())
		require.NoError(t, err)
		assert.Equal(t, privateAreas[i].Title, string(payload))
		_, err = reader.Open("files/" + strconv.FormatInt(privateFiles[1-i].ID, 10))
		require.ErrorIs(t, err, os.ErrNotExist)
		_, err = reader.Open("files/9999")
		require.ErrorIs(t, err, os.ErrNotExist)
		db.AssertExists(t, "task_attachments", map[string]interface{}{"id": orphanAttachments[i].ID, "file_id": 9999}, false)
		require.Contains(t, tasks, chore.ID)
		assert.Equal(t, TaskTypeHouseholdChore, tasks[chore.ID].TaskType)
	}
}
