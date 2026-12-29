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

var ErrTaskCreateReceiptUnavailable = errors.New("healthcare mutation receipt unavailable")

// TaskCreateReceipt is independent of the licensed audit product. Its row is
// inserted into the task's own transaction. Existence after commit proves the
// corresponding task creation committed, even when later file audit or response
// delivery fail. No payload, credentials, task text, or foreign-key cascade.
type TaskCreateReceipt struct {
	RequestID  string    `xorm:"varchar(32) not null pk"`
	ActorID    int64     `xorm:"bigint not null"`
	TaskID     int64     `xorm:"bigint not null"`
	ProjectID  int64     `xorm:"bigint not null"`
	RecordedAt time.Time `xorm:"not null"`
}

func (TaskCreateReceipt) TableName() string { return "healthcare_task_create_receipts" }

type TaskCreateDecision struct {
	// not_confirmed never means rollback. Reconcile a staged receipt by request ID.
	Outcome string `json:"outcome"`
	TaskID  int64  `json:"task_id,omitempty"`
}

type taskCreateCaptureKey struct{}

type TaskCreateCapture struct {
	requestID string
	receipt   *TaskCreateReceipt
	committed bool
}

func WithTaskCreateCapture(ctx context.Context, requestID string) (context.Context, *TaskCreateCapture) {
	capture := &TaskCreateCapture{requestID: requestID}
	return context.WithValue(ctx, taskCreateCaptureKey{}, capture), capture
}

func TaskCreateCaptureFrom(ctx context.Context) *TaskCreateCapture {
	capture, _ := ctx.Value(taskCreateCaptureKey{}).(*TaskCreateCapture)
	return capture
}

// Record must run after the task model has created its actual persisted ID,
// but before that exact session commits. No separate DB session or retry.
func (c *TaskCreateCapture) Record(s *xorm.Session, actorID, taskID, projectID int64) error {
	if c.receipt != nil || len(c.requestID) != 32 || actorID <= 0 || taskID <= 0 || projectID <= 0 {
		return ErrTaskCreateReceiptUnavailable
	}
	receipt := &TaskCreateReceipt{
		RequestID: c.requestID, ActorID: actorID, TaskID: taskID,
		ProjectID: projectID, RecordedAt: time.Now().UTC(),
	}
	n, err := s.Insert(receipt)
	if err != nil || n != 1 {
		// A driver error may contain SQL details; return only a fixed error.
		return ErrTaskCreateReceiptUnavailable
	}
	c.receipt = receipt
	return nil
}

// Call only after the actual transactional create has returned success.
func (c *TaskCreateCapture) MarkCommitted() {
	if c.receipt != nil {
		c.committed = true
	}
}

func (c *TaskCreateCapture) NeedsReconciliation() bool { return c.receipt != nil }

func (c *TaskCreateCapture) Decision() TaskCreateDecision {
	if c.committed && c.receipt != nil {
		return TaskCreateDecision{Outcome: "committed", TaskID: c.receipt.TaskID}
	}
	return TaskCreateDecision{Outcome: "not_confirmed"}
}
