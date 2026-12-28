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

var ErrProjectCreateReceiptUnavailable = errors.New("healthcare mutation receipt unavailable")

// ProjectCreateReceipt is independent of the licensed audit product. Its row is
// inserted into the project's own transaction. Existence after commit proves the
// corresponding project creation committed, even when later file audit or response
// delivery fail. No payload, credentials, project text, or foreign-key cascade.
type ProjectCreateReceipt struct {
	RequestID  string    `xorm:"varchar(32) not null pk"`
	ActorID    int64     `xorm:"bigint not null"`
	ProjectID  int64     `xorm:"bigint not null"`
	OwnerID    int64     `xorm:"bigint not null"`
	ParentID   int64     `xorm:"bigint not null"`
	RecordedAt time.Time `xorm:"not null"`
}

func (ProjectCreateReceipt) TableName() string { return "healthcare_project_create_receipts" }

type ProjectCreateDecision struct {
	// not_confirmed never means rollback. Reconcile a staged receipt by request ID.
	Outcome   string `json:"outcome"`
	ProjectID int64  `json:"project_id,omitempty"`
}

type projectCreateCaptureKey struct{}

type ProjectCreateCapture struct {
	requestID string
	receipt   *ProjectCreateReceipt
	committed bool
}

func WithProjectCreateCapture(ctx context.Context, requestID string) (context.Context, *ProjectCreateCapture) {
	capture := &ProjectCreateCapture{requestID: requestID}
	return context.WithValue(ctx, projectCreateCaptureKey{}, capture), capture
}

func ProjectCreateCaptureFrom(ctx context.Context) *ProjectCreateCapture {
	capture, _ := ctx.Value(projectCreateCaptureKey{}).(*ProjectCreateCapture)
	return capture
}

// Record must run after the project model has created its actual persisted ID,
// but before that exact session commits. No separate DB session or retry.
func (c *ProjectCreateCapture) Record(s *xorm.Session, actorID, projectID, ownerID, parentID int64) error {
	if c.receipt != nil || len(c.requestID) != 32 || actorID <= 0 || projectID <= 0 || ownerID <= 0 || parentID < 0 {
		return ErrProjectCreateReceiptUnavailable
	}
	receipt := &ProjectCreateReceipt{
		RequestID: c.requestID, ActorID: actorID, ProjectID: projectID,
		OwnerID: ownerID, ParentID: parentID, RecordedAt: time.Now().UTC(),
	}
	n, err := s.Insert(receipt)
	if err != nil || n != 1 {
		// A driver error may contain SQL details; return only a fixed error.
		return ErrProjectCreateReceiptUnavailable
	}
	c.receipt = receipt
	return nil
}

// Call only after the actual transactional create has returned success.
func (c *ProjectCreateCapture) MarkCommitted() {
	if c.receipt != nil {
		c.committed = true
	}
}

func (c *ProjectCreateCapture) NeedsReconciliation() bool { return c.receipt != nil }

func (c *ProjectCreateCapture) Decision() ProjectCreateDecision {
	if c.committed && c.receipt != nil {
		return ProjectCreateDecision{Outcome: "committed", ProjectID: c.receipt.ProjectID}
	}
	return ProjectCreateDecision{Outcome: "not_confirmed"}
}
