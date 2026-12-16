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
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"

	"github.com/danielgtaylor/huma/v2"
)

func init() { AddRouteRegistrar(RegisterTaskPlanRoutes) }

func RegisterTaskPlanRoutes(api huma.API) {
	Register(api, huma.Operation{
		OperationID: "task-plan-read",
		Summary:     "Plan tasks for today",
		Description: "Selects estimated tasks across readable active projects within the available effort. The requested timezone defines the end of today. Recurring tasks contribute at most one occurrence. Tasks assigned only to other people are left out. In a project that several people can write to, each unclaimed household chore that is ready today goes to one of them, so everyone sees a share that fits their own budget.",
		Method:      http.MethodGet,
		Path:        "/task-plan",
		Tags:        []string{"tasks"},
	}, taskPlanRead)
}

type taskPlanResponse struct {
	CacheControl string `header:"Cache-Control"`
	Body         models.TaskPlan
}

func taskPlanRead(ctx context.Context, in *struct {
	Budget   int64  `query:"budget" required:"true" minimum:"0" maximum:"9007199254740991" doc:"Total available effort points."`
	Timezone string `query:"timezone" default:"UTC" doc:"An IANA timezone name."`
}) (*taskPlanResponse, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	zone, err := time.LoadLocation(in.Timezone)
	if err != nil || in.Timezone == "Local" {
		return nil, huma.Error422UnprocessableEntity("Choose a valid IANA timezone.")
	}
	s := db.NewReadSession()
	defer s.Close()
	plan, err := models.ReadTaskPlan(s, a, time.Now().In(zone), in.Budget)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &taskPlanResponse{CacheControl: "no-store", Body: plan}, nil
}
