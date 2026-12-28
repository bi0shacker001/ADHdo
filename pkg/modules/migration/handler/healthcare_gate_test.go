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

package handler

import (
	"bytes"
	"encoding/json"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/modules/migration"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthcareImportQueueAdmission(t *testing.T) {
	clearMigrationStatus(t)
	u := getTestUser(t)
	const kind = "synthetic-healthcare-file"
	state := registerStubFileMigrator(kind, nil)
	// Previously staged work is created in ordinary mode before the gate.
	status, err := migration.ClaimMigration(&stubFileMigrator{name: kind}, u)
	require.NoError(t, err)
	upload := storeTestUpload(t, status, []byte("Synthetic upload must remain unread"))
	event := &FileMigrationRequestedEvent{User: u, MigratorKind: kind, MigrationStatusID: status.ID}
	raw, err := json.Marshal(event)
	require.NoError(t, err)
	old := config.HealthcareEnabled.Get()
	config.HealthcareEnabled.Set(true)
	t.Cleanup(func() { config.HealthcareEnabled.Set(old); migration.RemoveImportUpload(status.ID, u.ID) })
	events.ClearDispatchedEvents()
	// Credential-check stub would return this distinct marker if called.
	var denied *migration.ErrHealthcareImportUnavailable
	err = StartMigration(t.Context(), &stubMigrator{NameValue: "synthetic-credential", CheckErr: &stubErr{Msg: "credential check must not run"}}, u)
	require.ErrorAs(t, err, &denied)
	err = StartFileMigration(&stubFileMigrator{name: kind, state: state}, u, bytes.NewReader([]byte("synthetic")), 9, nil)
	require.ErrorAs(t, err, &denied)
	err = (&FileMigrationListener{}).Handle(message.NewMessage("synthetic-file", raw))
	require.ErrorAs(t, err, &denied)
	// An unparseable credential payload must be denied before even decoding.
	err = (&MigrationListener{}).Handle(message.NewMessage("synthetic-remote", []byte("not JSON")))
	require.ErrorAs(t, err, &denied)
	assert.Zero(t, state.runs)
	assert.Empty(t, events.GetDispatchedEvents((&FileMigrationRequestedEvent{}).Name()))
	assert.Empty(t, events.GetDispatchedEvents((&MigrationRequestedEvent{}).Name()))
	migration.RemoveImportUpload(status.ID, u.ID)
	assertUploadKept(t, status.ID, upload)
	got, err := migration.GetMigrationStatusByID(status.ID)
	require.NoError(t, err)
	assert.True(t, got.FinishedAt.IsZero())
	require.NotNil(t, got.ActiveUserID)
	assert.Equal(t, u.ID, *got.ActiveUserID)
	assert.Empty(t, got.ErrorKind)
}
