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
	"strings"
	"time"

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web/handler"

	"github.com/danielgtaylor/huma/v2"
)

func init() { AddRouteRegistrar(RegisterSelfCareTaskRoutes) }

func RegisterSelfCareTaskRoutes(api huma.API) {
	Register(api, huma.Operation{
		OperationID: "self-care-tasks-create",
		Summary:     "Create a private self-care routine",
		Description: "Uses the signed-in account's private storage. If needed, creates the private area and routine in one transaction. The caller cannot select a project or owner.",
		Method:      http.MethodPost,
		Path:        "/self-care/tasks",
		Tags:        []string{"tasks"},
	}, selfCareTasksCreate)
}

func selfCareTasksCreate(ctx context.Context, in *struct {
	Body struct {
		Title       string    `json:"title" minLength:"1" doc:"The routine title."`
		StartDate   time.Time `json:"start_date" required:"true" doc:"Start of the recommendation window."`
		EndDate     time.Time `json:"end_date" required:"true" doc:"Exclusive end of the recommendation window."`
		Effort      *int      `json:"effort,omitempty" minimum:"1" maximum:"20" doc:"Optional estimate on the good-day effort scale."`
		RepeatAfter int64     `json:"repeat_after,omitempty" minimum:"0" doc:"Optional fixed interval in seconds between windows."`
	}
}) (*singleBody[models.Task], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(in.Body.Title)
	if title == "" {
		return nil, huma.Error422UnprocessableEntity("Enter a routine title.")
	}
	creation := &models.SelfCareTaskCreation{Task: models.Task{
		Title:       title,
		StartDate:   in.Body.StartDate,
		EndDate:     in.Body.EndDate,
		Effort:      in.Body.Effort,
		RepeatAfter: in.Body.RepeatAfter,
	}}
	if err := handler.DoCreate(ctx, creation, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.Task]{Body: &creation.Task}, nil
}
