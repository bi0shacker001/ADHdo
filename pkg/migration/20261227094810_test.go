package migration

import (
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/healthaudit"
	"github.com/stretchr/testify/require"
)

func TestHealthcareTaskChangeReceiptMigration(t *testing.T) {
	x, err := db.CreateTestEngine()
	require.NoError(t, err)
	table := healthaudit.TaskChangeReceipt{}
	require.NoError(t, x.DropTables(table))
	t.Cleanup(func() { require.NoError(t, x.DropTables(table)) })
	for _, migration := range migrations {
		if migration.ID != "20261227094810" {
			continue
		}
		require.NoError(t, migration.Migrate(x))
		receipt := &healthaudit.TaskChangeReceipt{
			RequestID: "0123456789abcdef0123456789abcdef", ActorID: 1, TaskID: 2,
			ProjectID: 3, Operation: "patch", RecordedAt: time.Now().UTC(),
		}
		n, err := x.Insert(receipt)
		require.NoError(t, err)
		require.Equal(t, int64(1), n)
		_, err = x.Insert(receipt)
		require.Error(t, err, "request ID is unique")
		require.Error(t, migration.Rollback(x), "never silently remove nonempty receipts")
		var stored healthaudit.TaskChangeReceipt
		found, err := x.ID(receipt.RequestID).Get(&stored)
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, receipt.TaskID, stored.TaskID)
		return
	}
	t.Fatal("migration not registered")
}
