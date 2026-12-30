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
	"testing"

	"code.vikunja.io/api/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHumaInfo covers the public instance-info endpoint. It needs no auth and
// always reports the running version.
func TestHumaInfo(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)

	rec := humaRequest(t, e, http.MethodGet, "/api/v2/info", "", "", "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Contains(t, body, "version")
	assert.Contains(t, body, "auth")
	assert.Contains(t, body, "available_migrators")
	assert.Equal(t, true, body["oauth_refresh_coded_refusals"])
	assert.Equal(t, true, body["user_settings_merge_patch"])
	assert.InDelta(t, 1, body["task_support_profile_version"], 0)
	assert.InDelta(t, 1, body["task_plan_version"], 0)

	require.Contains(t, body, "concurrent_writes")
	assert.Equal(t, config.DatabaseType.GetString() != "sqlite", body["concurrent_writes"])
}

// The issuer is a separately advertised OAuth capability, never a release version.
func TestHumaInfoOAuthIssuer(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	original := config.ServicePublicURL.GetString()
	defer config.ServicePublicURL.Set(original)

	var runningVersion any
	for _, publicURL := range []string{"http://localhost/", "https://adhdo.example.com/sub/"} {
		config.ServicePublicURL.Set(publicURL)
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/info", "", "", "")
		require.Equal(t, http.StatusOK, rec.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		if runningVersion == nil {
			runningVersion = body["version"]
		} else {
			assert.Equal(t, runningVersion, body["version"])
		}
		if publicURL == "http://localhost/" {
			assert.NotContains(t, body, "oauth_issuer")
		} else {
			assert.Equal(t, publicURL, body["oauth_issuer"])
		}
	}
}

func TestHumaInfoLegalLinks(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)

	config.LegalImprintURL.Set("https://example.com/imprint")
	config.LegalPrivacyURL.Set("https://example.com/privacy")
	config.Key("legal.imprint").Set(map[string]any{
		"text": "Imprint",
		"url":  "https://example.com/imprint",
	})
	config.Key("legal.terms").Set(map[string]any{
		"text": "Terms",
		"url":  "https://example.com/terms",
	})
	t.Cleanup(func() {
		config.LegalImprintURL.Set("")
		config.LegalPrivacyURL.Set("")
		config.Key("legal.imprint").Set(nil)
		config.Key("legal.terms").Set(nil)
	})

	rec := humaRequest(t, e, http.MethodGet, "/api/v2/info", "", "", "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	legal := body["legal"].(map[string]any)

	assert.Equal(t, "https://example.com/imprint", legal["imprint_url"])
	assert.Equal(t, "https://example.com/privacy", legal["privacy_policy_url"])
	// Deprecated urls first, the duplicate imprint entry dropped.
	assert.Equal(t, []any{
		map[string]any{
			"text": "Imprint",
			"url":  "https://example.com/imprint",
		},
		map[string]any{
			"text": "Privacy Policy",
			"url":  "https://example.com/privacy",
		},
		map[string]any{
			"text": "Terms",
			"url":  "https://example.com/terms",
		},
	}, legal["links"])
}
