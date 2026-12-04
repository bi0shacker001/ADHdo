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
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
	"xorm.io/xorm/schemas"
)

// SelfCareTaskCreation creates a routine in storage owned by the authenticated account.
type SelfCareTaskCreation struct {
	Task
}

func (creation *SelfCareTaskCreation) CanCreate(s *xorm.Session, a web.Auth) (bool, error) {
	account, err := user.GetFromAuth(a)
	if err != nil {
		return false, err
	}
	return account.ID > 0 && !account.IsBot(), nil
}

func (creation *SelfCareTaskCreation) Create(s *xorm.Session, a web.Auth) error {
	task := &creation.Task
	task.ProjectID = 0
	task.TaskType = TaskTypeSelfCare
	if !task.hasSelfCareWindow() {
		return InvalidFieldErrorWithMessage([]string{"start_date", "end_date"}, "Set a self-care window that ends after it starts.")
	}
	if err := validateTaskLimits(task, nil); err != nil {
		return err
	}

	// SQLite has no row locks. Take its write lock before looking up storage,
	// using an update that leaves the account and its timestamps unchanged.
	if db.Type() == schemas.SQLITE {
		if _, err := s.Exec("UPDATE users SET id = id WHERE id = ?", a.GetID()); err != nil {
			return err
		}
	}
	var account user.User
	found, err := lockingSession(s).ID(a.GetID()).Get(&account)
	if err != nil {
		return err
	}
	if !found || account.IsBot() {
		return ErrGenericForbidden{}
	}

	// Reuse the oldest active private area owned by this account. Existing
	// routines keep their project and task IDs regardless of where they live.
	project := Project{OwnerID: account.ID, AreaVisibility: AreaVisibilityPrivate}
	found, err = s.Where("is_archived = ?", false).Asc("id").Get(&project)
	if err != nil {
		return err
	}
	if !found {
		project = Project{Title: "Self Care", AreaVisibility: AreaVisibilityPrivate}
		if err := CreateProject(s, &project, &account, true, true); err != nil {
			return err
		}
	}

	task.ProjectID = project.ID
	allowed, err := task.CanCreate(s, &account)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrGenericForbidden{}
	}
	return task.Create(s, &account)
}
