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

package apiv2

import (
	"context"
	"net/http"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"github.com/danielgtaylor/huma/v2"
)

func init() { AddRouteRegistrar(RegisterTaskBreakdownRoutes) }

func RegisterTaskBreakdownRoutes(api huma.API) {
	Register(api, huma.Operation{
		OperationID: "task-breakdown-read",
		Summary:     "Read breakdown effort",
		Description: "Sums current effort for visible leaf subtasks, excluding trashed tasks and intermediate parents.",
		Method:      http.MethodGet,
		Path:        "/tasks/{task}/breakdown",
		Tags:        []string{"tasks"},
	}, taskBreakdownRead)
	Register(api, huma.Operation{
		OperationID: "task-breakdown-create",
		Summary:     "Save an ordered task breakdown",
		Description: "Creates all steps, effort estimates, the dependencies and assignees each step names, atomically. Requires write access to the parent, and keeps existing subtasks intact.",
		Method:      http.MethodPost,
		Path:        "/tasks/{task}/breakdown",
		Tags:        []string{"tasks"},
	}, taskBreakdownCreate)
}

type taskBreakdownSummary struct {
	Effort   int64 `json:"effort" doc:"Current sum of visible leaf estimates."`
	HasSteps bool  `json:"has_steps" doc:"Whether the task has visible, non-trashed subtasks."`
}

func taskBreakdownRead(ctx context.Context, in *struct {
	Task int64 `path:"task" doc:"Numeric parent task ID."`
}) (*singleBody[taskBreakdownSummary], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	effort, hasSteps, err := models.TaskBreakdownEffort(s, a, in.Task, func(task *models.Task) int {
		if task.Effort == nil {
			return 0
		}
		return *task.Effort
	})
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[taskBreakdownSummary]{Body: &taskBreakdownSummary{Effort: effort, HasSteps: hasSteps}}, nil
}

func taskBreakdownCreate(ctx context.Context, in *struct {
	Task int64 `path:"task" doc:"Numeric parent task ID."`
	Body struct {
		Steps []struct {
			Title      string `json:"title" minLength:"1" doc:"Actionable step title."`
			Effort     int    `json:"effort" minimum:"1" maximum:"20" doc:"Estimated effort for this step."`
			DependsOn  []int  `json:"depends_on,omitempty" required:"false" doc:"Zero-based indexes of earlier steps this step waits for. Steps without dependencies can be done in any order."`
			AssigneeID int64  `json:"assignee_id,omitempty" required:"false" doc:"The user this step goes to. They need access to the project. Omit to leave the step unassigned."`
		} `json:"steps" minItems:"1" maxItems:"100" doc:"Steps in their suggested order."`
	}
}) (*singleBody[taskBreakdownSummary], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	plan := models.TaskBreakdownPlan{}
	var total int64
	for _, step := range in.Body.Steps {
		plan.Steps = append(plan.Steps, step.Title)
		plan.Efforts = append(plan.Efforts, step.Effort)
		plan.DependsOn = append(plan.DependsOn, step.DependsOn)
		plan.AssigneeIDs = append(plan.AssigneeIDs, step.AssigneeID)
		total += int64(step.Effort)
	}
	s := db.NewSession()
	defer s.Close()
	_, err = models.CreateTaskBreakdown(s, a, in.Task, plan, func(task *models.Task, effort int) {
		task.Effort = &effort
	})
	if err != nil {
		_ = s.Rollback()
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[taskBreakdownSummary]{Body: &taskBreakdownSummary{Effort: total, HasSteps: true}}, nil
}
