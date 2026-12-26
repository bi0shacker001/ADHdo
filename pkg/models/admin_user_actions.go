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
	"maps"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/notifications"
	"code.vikunja.io/api/pkg/user"

	"xorm.io/builder"
	"xorm.io/xorm"
)

// GetUserAsAdmin loads any user by ID, including disabled and locked accounts.
func GetUserAsAdmin(s *xorm.Session, id int64) (*user.User, error) {
	if id < 1 {
		return nil, user.ErrUserDoesNotExist{UserID: id}
	}
	target := &user.User{ID: id}
	has, err := s.Get(target)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, user.ErrUserDoesNotExist{UserID: id}
	}
	return target, nil
}

// SetUserAdminFlag sets a user's instance-admin flag. Demoting the last
// reachable admin is refused via GuardLastAdmin. It does not commit; the caller
// owns the transaction.
func SetUserAdminFlag(s *xorm.Session, doer *user.User, id int64, isAdmin bool) (*user.User, error) {
	target, err := GetUserAsAdmin(s, id)
	if err != nil {
		return nil, err
	}

	if !isAdmin {
		if err := user.GuardLastAdmin(s, target); err != nil {
			return nil, err
		}
	}

	target.IsAdmin = isAdmin
	if _, err := s.ID(target.ID).Cols("is_admin").Update(target); err != nil {
		return nil, err
	}

	if isAdmin {
		events.DispatchOnCommit(s, &AdminUserAdminGrantedEvent{User: target, Doer: doer})
	} else {
		events.DispatchOnCommit(s, &AdminUserAdminRevokedEvent{User: target, Doer: doer})
	}
	return target, nil
}

// SetUserStatusAsAdmin sets a user's account status. Moving the last reachable
// admin out of Active is refused via GuardLastAdmin (any non-Active status
// blocks login, so it is equivalent to demotion). It does not commit; the caller
// owns the transaction.
func SetUserStatusAsAdmin(s *xorm.Session, doer *user.User, id int64, status user.Status) (*user.User, error) {
	target, err := GetUserAsAdmin(s, id)
	if err != nil {
		return nil, err
	}

	if target.IsAdmin && status != user.StatusActive {
		if err := user.GuardLastAdmin(s, target); err != nil {
			return nil, err
		}
	}

	if err := ChangeUserStatus(s, doer, target, status); err != nil {
		return nil, err
	}
	return target, nil
}

// ChangeUserStatus skips the last-admin guard.
func ChangeUserStatus(s *xorm.Session, doer *user.User, target *user.User, status user.Status) error {
	oldStatus := target.Status
	if err := user.SetUserStatus(s, target, status); err != nil {
		return err
	}
	// Reflect the change on the caller's struct; GetUserByID refuses disabled accounts.
	target.Status = status

	if status != user.StatusActive {
		if err := DeleteAllUserSessions(s, target.ID); err != nil {
			return err
		}
	}

	events.DispatchOnCommit(s, &AdminUserStatusChangedEvent{
		User:      target,
		Doer:      doer,
		OldStatus: oldStatus,
		NewStatus: status,
	})
	return nil
}

// SetUserPasswordAsAdmin sets a new password for a local account and
// invalidates all of the user's sessions, mirroring the self-service flows.
// Non-local accounts are refused explicitly: unlike self-service, no
// old-password verification runs here to catch them. It does not commit; the
// caller owns the transaction.
func SetUserPasswordAsAdmin(s *xorm.Session, doer *user.User, id int64, newPassword string) (*user.User, error) {
	target, err := GetUserAsAdmin(s, id)
	if err != nil {
		return nil, err
	}

	if !target.IsLocalUser() {
		return nil, &user.ErrAccountIsNotLocal{UserID: target.ID}
	}

	if err := SetUserPasswordAndInvalidateSessions(s, target, newPassword); err != nil {
		return nil, err
	}

	if config.MailerEnabled.GetBool() {
		if err := notifications.Notify(target, &user.PasswordChangedNotification{User: target}, s); err != nil {
			return nil, err
		}
	}

	events.DispatchOnCommit(s, &AdminUserPasswordSetEvent{User: target, Doer: doer})
	return target, nil
}

// Only explicitly recognized, scalar display preferences are available to support
// operators. Unknown data is private to the owner, including health preferences.
func adminDisplaySettingAllowed(key string, value any) bool {
	text, ok := value.(string)
	if !ok {
		return false
	}
	switch key {
	case "color_schema":
		return text == "light" || text == "dark" || text == "auto"
	case "default_view":
		return text == "first" || text == "list" || text == "gantt" || text == "table" || text == "kanban"
	}
	return false
}

func NewAdminUserGeneralSettings(u *user.User) *UserGeneralSettings {
	settings := NewUserGeneralSettings(u)
	safe := map[string]any{}
	if values, ok := u.FrontendSettings.(map[string]any); ok {
		for key, value := range values {
			if adminDisplaySettingAllowed(key, value) {
				safe[key] = value
			}
		}
	}
	settings.FrontendSettings = safe
	// Provider-controlled optional links can contain private account metadata.
	settings.ExtraSettingsLinks = nil
	return settings
}

// Merge the allowed portion, rather than replacing the owner's arbitrary JSON.
// Missing fields (including a merge-patch deletion) never remove private data.
func mergeAdminDisplaySettings(existing, proposed any) (any, error) {
	if proposed == nil {
		return existing, nil
	}
	changes, ok := proposed.(map[string]any)
	if !ok {
		return nil, ErrGenericForbidden{}
	}
	if len(changes) == 0 {
		return existing, nil
	}
	for key, value := range changes {
		if !adminDisplaySettingAllowed(key, value) {
			return nil, ErrGenericForbidden{}
		}
	}
	merged := map[string]any{}
	if existing != nil {
		current, ok := existing.(map[string]any)
		if !ok {
			// Historical arbitrary JSON is not discarded to apply display settings.
			return nil, ErrGenericForbidden{}
		}
		maps.Copy(merged, current)
	}
	maps.Copy(merged, changes)
	return merged, nil
}

// UpdateUserSettingsAsAdmin checks the default project against the target
// user's permissions, not the admin's.
func UpdateUserSettingsAsAdmin(s *xorm.Session, doer *user.User, id int64, settings *UserGeneralSettings) (*user.User, error) {
	target, err := GetUserAsAdmin(lockingSession(s), id)
	if err != nil {
		return nil, err
	}

	before := NewAdminUserGeneralSettings(target)
	merged, err := mergeAdminDisplaySettings(target.FrontendSettings, settings.FrontendSettings)
	if err != nil {
		return nil, err
	}
	// Work on a copy so audit comparison and request object never carry private JSON.
	operational := *settings
	operational.FrontendSettings = merged
	if err := UpdateUserGeneralSettings(s, target, &operational); err != nil {
		return nil, err
	}

	changed, err := changedGeneralSettings(before, NewAdminUserGeneralSettings(target))
	if err != nil {
		return nil, err
	}

	events.DispatchOnCommit(s, &AdminUserSettingsUpdatedEvent{User: target, Doer: doer, ChangedFields: changed})
	return target, nil
}

// RequestPasswordResetAsAdmin triggers the self-service password-reset email
// for a local account. The caller must ensure the mailer is enabled —
// RequestUserPasswordResetToken silently skips the email otherwise. It does
// not commit; the caller owns the transaction.
func RequestPasswordResetAsAdmin(s *xorm.Session, doer *user.User, id int64) error {
	target, err := GetUserAsAdmin(s, id)
	if err != nil {
		return err
	}

	if !target.IsLocalUser() {
		return &user.ErrAccountIsNotLocal{UserID: target.ID}
	}

	// notifications.Notify silently drops emails for accounts ShouldNotify
	// refuses (bots, disabled accounts); surface that instead of
	// reporting a sent email.
	if target.IsBot() {
		return ErrInvalidData{Message: "bot accounts cannot receive password-reset emails"}
	}
	if _, err := user.GetUserByID(s, id); err != nil && !user.IsErrAccountLocked(err) {
		return err
	}

	if err := user.RequestUserPasswordResetToken(s, target); err != nil {
		return err
	}

	events.DispatchOnCommit(s, &AdminUserPasswordResetSentEvent{User: target, Doer: doer})
	return nil
}

// DeleteUserAsAdmin removes a user. mode "now" deletes immediately; any other
// value triggers the email-confirmation self-deletion flow. Deleting the last
// reachable admin is refused via GuardLastAdmin. It does not commit; the caller
// owns the transaction.
func DeleteUserAsAdmin(s *xorm.Session, doer *user.User, id int64, mode string) error {
	target, err := GetUserAsAdmin(s, id)
	if err != nil {
		return err
	}

	if err := user.GuardLastAdmin(s, target); err != nil {
		return err
	}

	if mode == "now" {
		err = DeleteUser(s, target)
	} else {
		err = user.RequestDeletion(s, target)
	}
	if err != nil {
		return err
	}

	events.DispatchOnCommit(s, &AdminUserDeletedEvent{User: target, Doer: doer, Mode: mode})
	return nil
}

// ListUsersAsAdmin queues an audit event because results include email addresses.
func ListUsersAsAdmin(s *xorm.Session, doer *user.User, search string, page, perPage int) ([]*user.User, int64, error) {
	events.DispatchOnCommit(s, &AdminUsersListedEvent{Doer: doer})

	query := s.Limit(perPage, (page-1)*perPage)
	if search != "" {
		query = query.Where(builder.Or(
			db.ILIKE("username", search),
			db.ILIKE("email", search),
		))
		order, args := db.SearchRelevanceOrder(search, "username", "email")
		query = query.OrderBy(order, args...)
	}
	query = query.OrderBy("id ASC")

	var users []*user.User
	total, err := query.FindAndCount(&users)
	if err != nil {
		return nil, 0, err
	}
	return users, total, nil
}
