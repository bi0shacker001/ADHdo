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

package webtests

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/healthaudit"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A synthetic link-share token as a client still holds it after link sharing
// was disabled, for example when an instance is switched to healthcare mode.
func syntheticLinkShareToken(t *testing.T) string {
	t.Helper()
	token, err := auth.NewLinkShareJWTAuthtoken(&models.LinkSharing{
		ID:          1,
		Hash:        "test",
		ProjectID:   1,
		Permission:  models.PermissionRead,
		SharingType: models.SharingTypeWithoutPassword,
		SharedByID:  1,
	})
	require.NoError(t, err)
	return token
}

func TestHealthcareLinkShareTokenRenewalRefused(t *testing.T) {
	e, path := healthcareAuditFixture(t)
	share := syntheticLinkShareToken(t)

	for _, uri := range []string{"/api/v1/user/token", "/api/v2/user/token"} {
		rec := humaRequest(t, e, http.MethodPost, uri, "", share, "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, uri+": "+rec.Body.String())
		assert.NotContains(t, rec.Body.String(), `"token"`, uri)
	}

	// Both refusals are in the ledger as decisions, without a credential
	// attributed to a link share and without the token itself.
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), share)
	refused := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var event healthaudit.Event
		require.NoError(t, json.Unmarshal([]byte(line), &event))
		if event.Stage == "response_admitted" && event.Method == http.MethodPost && event.Status == http.StatusUnauthorized {
			refused[event.Route] = true
			assert.Zero(t, event.CredentialID)
		}
	}
	assert.True(t, refused["/api/v1/user/token"], "missing v1 refusal")
	assert.True(t, refused["/api/v2/user/token"], "missing v2 refusal")
}

func TestLinkShareTokenRenewalFollowsLinkSharingSetting(t *testing.T) {
	t.Run("disabled: v1 refuses like v2", func(t *testing.T) {
		old := config.ServiceEnableLinkSharing.GetBool()
		config.ServiceEnableLinkSharing.Set(false)
		t.Cleanup(func() { config.ServiceEnableLinkSharing.Set(old) })
		e, err := setupTestEnv()
		require.NoError(t, err)
		share := syntheticLinkShareToken(t)

		for _, uri := range []string{"/api/v1/user/token", "/api/v2/user/token"} {
			rec := humaRequest(t, e, http.MethodPost, uri, "", share, "")
			assert.Equal(t, http.StatusUnauthorized, rec.Code, uri+": "+rec.Body.String())
			assert.NotContains(t, rec.Body.String(), `"token"`, uri)
		}
	})

	t.Run("enabled: v1 still renews", func(t *testing.T) {
		old := config.ServiceEnableLinkSharing.GetBool()
		config.ServiceEnableLinkSharing.Set(true)
		t.Cleanup(func() { config.ServiceEnableLinkSharing.Set(old) })
		e, err := setupTestEnv()
		require.NoError(t, err)

		rec := humaRequest(t, e, http.MethodPost, "/api/v1/user/token", "", syntheticLinkShareToken(t), "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"token":"`)
	})
}
