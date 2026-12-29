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
)

// TaskCollectionResult records the actual persisted task identities on this
// response page, not the estimate of all matching rows, query, or task content.
// An empty array explicitly denotes a successful empty page. Expanded related
// records are outside this first typed attribution boundary.
type TaskCollectionResult struct {
	TopLevelTaskIDs []int64 `json:"top_level_task_ids"`
}

type taskCollectionCaptureKey struct{}

// TaskCollectionCapture belongs to one request only. The route middleware
// installs it for the supported GETs; handlers never capture ordinary requests.
type TaskCollectionCapture struct {
	result *TaskCollectionResult
}

func WithTaskCollectionCapture(ctx context.Context) (context.Context, *TaskCollectionCapture) {
	c := &TaskCollectionCapture{}
	return context.WithValue(ctx, taskCollectionCaptureKey{}, c), c
}

func TaskCollectionCaptureFrom(ctx context.Context) *TaskCollectionCapture {
	c, _ := ctx.Value(taskCollectionCaptureKey{}).(*TaskCollectionCapture)
	return c
}

// Record transfers ownership of the freshly constructed slice to the request
// capture, without a second body buffer or an additional copy of the IDs.
func (c *TaskCollectionCapture) Record(ids []int64) error {
	if c.result != nil {
		return errors.New("task collection captured more than once")
	}
	for _, id := range ids {
		if id <= 0 {
			return errors.New("invalid task ID in collection")
		}
	}
	if ids == nil {
		ids = []int64{}
	}
	c.result = &TaskCollectionResult{TopLevelTaskIDs: ids}
	return nil
}

func (c *TaskCollectionCapture) Result() (*TaskCollectionResult, error) {
	if c.result == nil {
		return nil, errors.New("task collection response was not captured")
	}
	return c.result, nil
}
