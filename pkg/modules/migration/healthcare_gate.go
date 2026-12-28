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

package migration

import (
	"net/http"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/web"
)

// ErrHealthcareImportUnavailable contains no import data or provider credentials.
type ErrHealthcareImportUnavailable struct{}

func (*ErrHealthcareImportUnavailable) Error() string {
	return "Import is unavailable in healthcare mode"
}

const ErrCodeHealthcareImportUnavailable = 14043

func (err *ErrHealthcareImportUnavailable) HTTPError() web.HTTPError {
	return web.HTTPError{
		HTTPCode: http.StatusForbidden,
		Code:     ErrCodeHealthcareImportUnavailable,
		Message:  err.Error(),
	}
}

// CheckImportAdmission is a fail-closed mode gate at the independent
// request, queue and write boundaries. Existing imports do not use the
// healthcare transactional mutation receipts.
func CheckImportAdmission() error {
	if config.HealthcareEnabled.GetBool() {
		return &ErrHealthcareImportUnavailable{}
	}
	return nil
}
