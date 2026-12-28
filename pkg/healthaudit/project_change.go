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

var ErrProjectChangeReceiptUnavailable = errors.New("healthcare mutation receipt unavailable")

// ProjectChangeReceipt is inserted before the transaction committing one actual
// project metadata update. No content, credentials or cascading foreign keys.
type ProjectChangeReceipt struct {
	RequestID  string    `xorm:"varchar(32) not null pk"`
	ActorID    int64     `xorm:"bigint not null"`
	ProjectID  int64     `xorm:"bigint not null"`
	OwnerID    int64     `xorm:"bigint not null"`
	ParentID   int64     `xorm:"bigint not null"`
	Operation  string    `xorm:"varchar(8) not null"`
	RecordedAt time.Time `xorm:"not null"`
}

func (ProjectChangeReceipt) TableName() string { return "healthcare_project_change_receipts" }

type ProjectChangeDecision struct {
	ReceiptRequestID string `json:"receipt_request_id"`
	Operation        string `json:"operation"`
	Outcome          string `json:"outcome"`
	ProjectID        int64  `json:"project_id,omitempty"`
}

type projectChangeCaptureKey struct{}

type ProjectChangeCapture struct {
	requestID string
	operation string
	targetID  int64
	receipt   *ProjectChangeReceipt
	committed bool
}

func WithProjectChangeCapture(ctx context.Context, id, operation string, projectID int64) (context.Context, *ProjectChangeCapture) {
	c := &ProjectChangeCapture{requestID: id, operation: operation, targetID: projectID}
	return context.WithValue(ctx, projectChangeCaptureKey{}, c), c
}

func ProjectChangeCaptureFrom(ctx context.Context) *ProjectChangeCapture {
	c, _ := ctx.Value(projectChangeCaptureKey{}).(*ProjectChangeCapture)
	return c
}

// The outer PATCH and its trusted internal PUT share this one receipt identity.
func (c *ProjectChangeCapture) RequestID() string { return c.requestID }
func (c *ProjectChangeCapture) IsPatchFor(projectID int64) bool {
	return c.operation == "patch" && c.targetID == projectID && projectID > 0
}
func (c *ProjectChangeCapture) NeedsReconciliation() bool { return c.receipt != nil }

func (c *ProjectChangeCapture) Record(s *xorm.Session, actorID, projectID, ownerID, parentID int64) error {
	if c.receipt != nil || len(c.requestID) != 32 || actorID <= 0 || projectID <= 0 ||
		projectID != c.targetID || ownerID <= 0 || parentID < 0 ||
		(c.operation != "put" && c.operation != "patch") {
		return ErrProjectChangeReceiptUnavailable
	}
	receipt := &ProjectChangeReceipt{RequestID: c.requestID, ActorID: actorID, ProjectID: projectID,
		OwnerID: ownerID, ParentID: parentID, Operation: c.operation, RecordedAt: time.Now().UTC()}
	n, err := s.Insert(receipt)
	if err != nil || n != 1 {
		return ErrProjectChangeReceiptUnavailable
	}
	c.receipt = receipt
	return nil
}

func (c *ProjectChangeCapture) MarkCommitted() {
	if c.receipt != nil {
		c.committed = true
	}
}

func (c *ProjectChangeCapture) Decision(notModified bool) ProjectChangeDecision {
	decision := ProjectChangeDecision{ReceiptRequestID: c.requestID, Operation: c.operation, Outcome: "not_confirmed"}
	if c.committed && c.receipt != nil {
		decision.Outcome = "committed"
		decision.ProjectID = c.receipt.ProjectID
	} else if notModified && c.operation == "patch" && c.receipt == nil {
		// Huma's PATCH returns 304 when a GET+patch leaves data unchanged,
		// before it dispatches a PUT. No receipt or DB write is claimed.
		decision.Outcome = "not_modified"
	}
	return decision
}
