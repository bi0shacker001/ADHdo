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

var ErrTaskChangeReceiptUnavailable = errors.New("healthcare mutation receipt unavailable")

// TaskChangeReceipt is inserted before the transaction committing one actual
// task update, soft delete or restore. No content, credentials or cascading foreign keys.
type TaskChangeReceipt struct {
	RequestID  string    `xorm:"varchar(32) not null pk"`
	ActorID    int64     `xorm:"bigint not null"`
	TaskID     int64     `xorm:"bigint not null"`
	ProjectID  int64     `xorm:"bigint not null"`
	Operation  string    `xorm:"varchar(8) not null"`
	RecordedAt time.Time `xorm:"not null"`
}

func (TaskChangeReceipt) TableName() string { return "healthcare_task_change_receipts" }

type TaskChangeDecision struct {
	ReceiptRequestID string `json:"receipt_request_id"`
	Operation        string `json:"operation"`
	Outcome          string `json:"outcome"`
	TaskID           int64  `json:"task_id,omitempty"`
}

type taskChangeCaptureKey struct{}

type TaskChangeCapture struct {
	requestID string
	operation string
	targetID  int64
	receipt   *TaskChangeReceipt
	committed bool
}

func WithTaskChangeCapture(ctx context.Context, id, operation string, taskID int64) (context.Context, *TaskChangeCapture) {
	c := &TaskChangeCapture{requestID: id, operation: operation, targetID: taskID}
	return context.WithValue(ctx, taskChangeCaptureKey{}, c), c
}

func TaskChangeCaptureFrom(ctx context.Context) *TaskChangeCapture {
	c, _ := ctx.Value(taskChangeCaptureKey{}).(*TaskChangeCapture)
	return c
}

// The outer PATCH and its trusted internal PUT share this one receipt identity.
func (c *TaskChangeCapture) RequestID() string { return c.requestID }
func (c *TaskChangeCapture) IsPatchFor(taskID int64) bool {
	return c.operation == "patch" && c.targetID == taskID && taskID > 0
}
func (c *TaskChangeCapture) NeedsReconciliation() bool { return c.receipt != nil }

func (c *TaskChangeCapture) Record(s *xorm.Session, actorID, taskID, projectID int64) error {
	if c.receipt != nil || len(c.requestID) != 32 || actorID <= 0 || taskID <= 0 ||
		taskID != c.targetID || projectID <= 0 ||
		(c.operation != "put" && c.operation != "patch" && c.operation != "delete" && c.operation != "restore") {
		return ErrTaskChangeReceiptUnavailable
	}
	receipt := &TaskChangeReceipt{RequestID: c.requestID, ActorID: actorID, TaskID: taskID,
		ProjectID: projectID, Operation: c.operation, RecordedAt: time.Now().UTC()}
	n, err := s.Insert(receipt)
	if err != nil || n != 1 {
		return ErrTaskChangeReceiptUnavailable
	}
	c.receipt = receipt
	return nil
}

func (c *TaskChangeCapture) MarkCommitted() {
	if c.receipt != nil {
		c.committed = true
	}
}

func (c *TaskChangeCapture) Decision(notModified bool) TaskChangeDecision {
	decision := TaskChangeDecision{ReceiptRequestID: c.requestID, Operation: c.operation, Outcome: "not_confirmed"}
	if c.committed && c.receipt != nil {
		decision.Outcome = "committed"
		decision.TaskID = c.receipt.TaskID
	} else if notModified && c.operation == "patch" && c.receipt == nil {
		// Huma's PATCH returns 304 when a GET+patch leaves data unchanged,
		// before it dispatches a PUT. No receipt or DB write is claimed.
		decision.Outcome = "not_modified"
	}
	return decision
}
