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

package models

import (
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

const (
	AreaVisibilityProject = "project"
	AreaVisibilityPrivate = "private"

	TaskTypeOrdinary       = "ordinary"
	TaskTypeHouseholdChore = "household_chore"
	TaskTypeSelfCare       = "self_care"
)

func (p *Project) isPrivateArea() bool {
	return p.AreaVisibility == AreaVisibilityPrivate
}

func (p *Project) privateAreaDenies(a web.Auth) bool {
	_, isShare := a.(*LinkSharing)
	return p.isPrivateArea() && (isShare || p.OwnerID != a.GetID())
}

func (p *Project) validateAreaCreation(bot bool) error {
	switch p.AreaVisibility {
	case "":
		return nil
	case AreaVisibilityProject, AreaVisibilityPrivate:
	default:
		return InvalidFieldErrorWithMessage([]string{"area_visibility"}, "Use project or private visibility")
	}
	if p.parentID() != 0 {
		return InvalidFieldErrorWithMessage([]string{"parent_project_id"}, "Functional areas must be top-level projects")
	}
	if bot && p.isPrivateArea() {
		return ErrGenericForbidden{}
	}
	return nil
}

func (t *Task) validateTypeForProject(project *Project) error {
	switch t.TaskType {
	case TaskTypeOrdinary, TaskTypeHouseholdChore:
		return nil
	case TaskTypeSelfCare:
		if project.isPrivateArea() {
			return nil
		}
		return InvalidFieldErrorWithMessage([]string{"task_type"}, "Self-care tasks require a private functional area")
	default:
		return InvalidFieldErrorWithMessage([]string{"task_type"}, "Use ordinary, household_chore, or self_care")
	}
}

func (t *Task) validateAreaUpdate(s *xorm.Session, old *Task) error {
	if t.ProjectID != old.ProjectID {
		source, err := GetProjectSimpleByID(s, old.ProjectID)
		if err != nil {
			return err
		}
		target, err := GetProjectSimpleByID(s, t.ProjectID)
		if err != nil {
			return err
		}
		if source.isPrivateArea() || target.isPrivateArea() {
			return InvalidFieldErrorWithMessage([]string{"project_id"}, "Tasks cannot move into or out of a private area")
		}
		return t.validateTypeForProject(target)
	}
	if t.TaskType == old.TaskType {
		return nil
	}
	project, err := GetProjectSimpleByID(s, t.ProjectID)
	if err != nil {
		return err
	}
	return t.validateTypeForProject(project)
}
