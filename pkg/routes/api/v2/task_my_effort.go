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

func init() { AddRouteRegistrar(RegisterTaskMyEffortRoutes) }

func RegisterTaskMyEffortRoutes(api huma.API) {
	Register(api, huma.Operation{
		OperationID: "task-my-effort-read",
		Summary:     "Read your effort for a task",
		Description: "Returns the effort that counts for you: your own value if you set one, otherwise the shared default. Requires read access to the task.",
		Method:      http.MethodGet,
		Path:        "/tasks/{task}/my-effort",
		Tags:        []string{"tasks"},
	}, taskMyEffortRead)
	Register(api, huma.Operation{
		OperationID: "task-my-effort-update",
		Summary:     "Set your effort for a task",
		Description: "On a task nobody has sized, the value becomes the shared default. Otherwise it is kept as your own value and leaves the default alone; send the default or 0 to go back to it. Requires write access to the task.",
		Method:      http.MethodPut,
		Path:        "/tasks/{task}/my-effort",
		Tags:        []string{"tasks"},
	}, taskMyEffortUpdate)
}

func taskMyEffortRead(ctx context.Context, in *struct {
	Task int64 `path:"task" doc:"Numeric task ID."`
}) (*singleBody[models.MyTaskEffort], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()
	mine, err := models.ReadMyTaskEffort(s, a, in.Task)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.MyTaskEffort]{Body: &mine}, nil
}

func taskMyEffortUpdate(ctx context.Context, in *struct {
	Task int64 `path:"task" doc:"Numeric task ID."`
	Body struct {
		Effort int `json:"effort" minimum:"0" maximum:"20" doc:"Your effort from 1 to 20, or 0 to use the shared default."`
	}
}) (*singleBody[models.MyTaskEffort], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewSession()
	defer s.Close()
	mine, err := models.SetMyTaskEffort(s, a, in.Task, in.Body.Effort)
	if err != nil {
		_ = s.Rollback()
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.MyTaskEffort]{Body: &mine}, nil
}
