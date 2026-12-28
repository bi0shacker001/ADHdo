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

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthcareImportWriteBoundary(t *testing.T) {
	old := config.HealthcareEnabled.Get()
	config.HealthcareEnabled.Set(true)
	t.Cleanup(func() { config.HealthcareEnabled.Set(old) })
	events.ClearDispatchedEvents()
	var denied *ErrHealthcareImportUnavailable
	// Nil fixture arguments would be invalid or panic after admission;
	// these entry points must stop before examining them.
	_, err := AuthURLForUser(nil, 1)
	require.ErrorAs(t, err, &denied)
	_, err = ClaimMigration(nil, nil)
	require.ErrorAs(t, err, &denied)
	require.ErrorAs(t, StoreImportUpload(nil, nil, nil, 0), &denied)
	_, _, _, err = OpenImportUpload(nil)
	require.ErrorAs(t, err, &denied)
	require.ErrorAs(t, InsertFromStructure(nil, nil), &denied)
	require.ErrorAs(t, InsertFromStructureWithFileProvider(nil, nil, nil), &denied)
	assert.Equal(t, "Import is unavailable in healthcare mode", denied.Error())
	assert.Equal(t, 403, denied.HTTPError().HTTPCode)
	config.HealthcareEnabled.Set(false)
	require.NoError(t, CheckImportAdmission())
}

func TestHealthcareImportCleanupPreservesStagedFiles(t *testing.T) {
	clearMigrationStatus(t)
	finished := claimWithUpload(t, 1, "Synthetic prior finished upload")
	require.NoError(t, FinishMigration(finished))
	abandoned := claimWithUpload(t, 2, "Synthetic prior abandoned upload")
	s := db.NewSession()
	_, err := s.Where("id = ?", abandoned.ID).Cols("started_at").Update(&Status{StartedAt: time.Now().Add(-time.Hour)})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	require.NoError(t, s.Close())
	old := config.HealthcareEnabled.Get()
	config.HealthcareEnabled.Set(true)
	t.Cleanup(func() { config.HealthcareEnabled.Set(old) })
	cleanupImportUploads()
	for _, status := range []*Status{finished, abandoned} {
		db.AssertExists(t, "files", map[string]any{"id": *status.UploadFileID}, false)
		persisted, err := GetMigrationStatusByID(status.ID)
		require.NoError(t, err)
		require.NotNil(t, persisted.UploadFileID)
		assert.Equal(t, *status.UploadFileID, *persisted.UploadFileID)
	}
	// Disposable ordinary-mode positive control, not a production cleanup.
	config.HealthcareEnabled.Set(false)
	cleanupImportUploads()
	for _, status := range []*Status{finished, abandoned} {
		db.AssertMissing(t, "files", map[string]any{"id": *status.UploadFileID})
	}
}
