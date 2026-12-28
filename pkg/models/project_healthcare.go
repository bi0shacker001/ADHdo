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
	"math"
	"net/http"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/web"
)

type ErrHealthcareProjectChangeUnavailable struct{}

func (ErrHealthcareProjectChangeUnavailable) Error() string {
	return "This project change is unavailable in healthcare mode"
}

const ErrCodeHealthcareProjectChangeUnavailable = 3022

func (err ErrHealthcareProjectChangeUnavailable) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: http.StatusForbidden, Code: ErrCodeHealthcareProjectChangeUnavailable, Message: err.Error()}
}

// A single-project receipt does not attribute descendant archive changes,
// inherited permission changes or sibling position healing. Refuse these
// operations before the model mutates anything, rather than claiming coverage.
// Ordinary mode retains the existing project update behavior.
func checkHealthcareProjectUpdate(project, stored *Project, updateBackground bool) error {
	if !config.HealthcareEnabled.GetBool() {
		return nil
	}
	if isReparent(project, stored) || project.IsArchived != stored.IsArchived ||
		project.Position < 0.1 || math.IsNaN(project.Position) || math.IsInf(project.Position, 0) ||
		updateBackground {
		return ErrHealthcareProjectChangeUnavailable{}
	}
	return nil
}
