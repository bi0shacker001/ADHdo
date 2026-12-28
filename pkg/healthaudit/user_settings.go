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

package healthaudit

import (
	"context"
	"errors"
	"time"

	"xorm.io/xorm"
)

var ErrUserSettingsReceiptUnavailable = errors.New("healthcare mutation receipt unavailable")

// UserSettingsReceipt records a successful self-settings transaction, not values
// or the existence of a particular personal wellbeing or task-support setting.
type UserSettingsReceipt struct {
	RequestID  string    `xorm:"varchar(32) not null pk"`
	ActorID    int64     `xorm:"bigint not null"`
	Operation  string    `xorm:"varchar(8) not null"`
	RecordedAt time.Time `xorm:"not null"`
}

func (UserSettingsReceipt) TableName() string { return "healthcare_user_settings_receipts" }

type UserSettingsDecision struct {
	ReceiptRequestID string `json:"receipt_request_id"`
	Operation        string `json:"operation"`
	Outcome          string `json:"outcome"`
	ActorID          int64  `json:"actor_id,omitempty"`
}
type userSettingsCaptureKey struct{}
type UserSettingsCapture struct {
	requestID string
	operation string
	receipt   *UserSettingsReceipt
	committed bool
}

func WithUserSettingsCapture(ctx context.Context, id, operation string) (context.Context, *UserSettingsCapture) {
	c := &UserSettingsCapture{requestID: id, operation: operation}
	return context.WithValue(ctx, userSettingsCaptureKey{}, c), c
}
func UserSettingsCaptureFrom(ctx context.Context) *UserSettingsCapture {
	c, _ := ctx.Value(userSettingsCaptureKey{}).(*UserSettingsCapture)
	return c
}
func (c *UserSettingsCapture) RequestID() string         { return c.requestID }
func (c *UserSettingsCapture) IsPatch() bool             { return c.operation == "patch" }
func (c *UserSettingsCapture) NeedsReconciliation() bool { return c.receipt != nil }
func (c *UserSettingsCapture) Record(s *xorm.Session, actorID int64) error {
	if c.receipt != nil || len(c.requestID) != 32 || actorID <= 0 || (c.operation != "post" && c.operation != "put" && c.operation != "patch") {
		return ErrUserSettingsReceiptUnavailable
	}
	// Verify the actual persisted authenticated user in the same transaction.
	var row struct{ ID int64 }
	found, err := s.Table("users").Where("id = ?", actorID).Cols("id").Get(&row)
	if err != nil || !found || row.ID != actorID {
		return ErrUserSettingsReceiptUnavailable
	}
	receipt := &UserSettingsReceipt{RequestID: c.requestID, ActorID: row.ID, Operation: c.operation, RecordedAt: time.Now().UTC()}
	n, err := s.Insert(receipt)
	if err != nil || n != 1 {
		return ErrUserSettingsReceiptUnavailable
	}
	c.receipt = receipt
	return nil
}
func (c *UserSettingsCapture) MarkCommitted() {
	if c.receipt != nil {
		c.committed = true
	}
}
func (c *UserSettingsCapture) Decision(notModified bool) UserSettingsDecision {
	d := UserSettingsDecision{ReceiptRequestID: c.requestID, Operation: c.operation, Outcome: "not_confirmed"}
	if c.committed && c.receipt != nil {
		d.Outcome = "committed"
		d.ActorID = c.receipt.ActorID
	} else if notModified && c.IsPatch() && c.receipt == nil {
		d.Outcome = "not_modified"
	}
	return d
}
