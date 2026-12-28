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
	"code.vikunja.io/api/pkg/healthaudit"
	"github.com/stretchr/testify/require"
)

func TestHealthcareProjectChangeReceiptMigration(t *testing.T) {
	x, err := db.CreateTestEngine()
	require.NoError(t, err)
	table := healthaudit.ProjectChangeReceipt{}
	require.NoError(t, x.DropTables(table))
	t.Cleanup(func() { require.NoError(t, x.DropTables(table)) })
	for _, migration := range migrations {
		if migration.ID != "20261228010500" {
			continue
		}
		require.NoError(t, migration.Migrate(x))
		receipt := &healthaudit.ProjectChangeReceipt{
			RequestID: "0123456789abcdef0123456789abcdef", ActorID: 1, ProjectID: 2,
			OwnerID: 3, ParentID: 0, Operation: "patch", RecordedAt: time.Now().UTC(),
		}
		n, err := x.Insert(receipt)
		require.NoError(t, err)
		require.Equal(t, int64(1), n)
		_, err = x.Insert(receipt)
		require.Error(t, err, "request ID is unique")
		require.Error(t, migration.Rollback(x), "never silently remove nonempty receipts")
		var stored healthaudit.ProjectChangeReceipt
		found, err := x.ID(receipt.RequestID).Get(&stored)
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, receipt.ProjectID, stored.ProjectID)
		return
	}
	t.Fatal("migration not registered")
}
