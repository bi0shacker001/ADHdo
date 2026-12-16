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

import "strings"

func (t *Task) validateEffort() error {
	if t.Effort != nil && (*t.Effort < 0 || *t.Effort > 20) {
		return InvalidFieldErrorWithMessage([]string{"effort"}, "Effort must be a whole number from 1 to 20, or 0 to clear it.")
	}
	return nil
}

func (t *Task) normalizePlanningFields() {
	if t.Effort != nil && *t.Effort == 0 {
		t.Effort = nil
	}
	if t.RecommendAfter != nil && t.RecommendAfter.IsZero() {
		t.RecommendAfter = nil
	}
	if t.Room != nil {
		room := strings.TrimSpace(*t.Room)
		if room == "" {
			t.Room = nil
		} else {
			t.Room = &room
		}
	}
	if t.CarryOver == nil {
		// The column is not nullable; missed windows expire unless asked otherwise.
		t.CarryOver = Ptr(false)
	}
}
