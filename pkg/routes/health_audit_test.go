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

package routes

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/healthaudit"
	"code.vikunja.io/api/pkg/log"
	"github.com/labstack/echo/v5"
)

func TestHealthResponseSuppressesSensitiveBodyWhenAuditFails(t *testing.T) {
	log.InitLogger()
	rec := httptest.NewRecorder()
	e := echo.New()
	r := echo.NewResponse(rec, e.Logger)
	w := &healthResponseWriter{ResponseWriter: rec, response: r, record: func(int) error { return errors.New("synthetic sink failure") }}
	w.Header().Set("Set-Cookie", "secret")
	w.Header().Set("Content-Length", "15")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte("synthetic secret")); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusServiceUnavailable || rec.Body.Len() != 0 || rec.Header().Get("Set-Cookie") != "" {
		t.Fatal("failed audit allowed sensitive response")
	}
}

func TestHealthcareRejectsEitherSentryIntegration(t *testing.T) {
	keys := []config.Key{config.ServiceEnableLinkSharing, config.ServiceEnableCaldav, config.WebhooksEnabled,
		config.PluginsEnabled, config.SentryEnabled, config.SentryFrontendEnabled}
	for _, key := range keys {
		old := key.Get()
		key.Set(false)
		t.Cleanup(func() { key.Set(old) })
	}
	if incompatibleHealthcareFeaturesEnabled() {
		t.Fatal("safe profile unexpectedly rejected")
	}
	for _, key := range keys {
		key.Set(true)
		if !incompatibleHealthcareFeaturesEnabled() {
			t.Errorf("failed to reject incompatible feature %s", key)
		}
		key.Set(false)
	}
}

func TestHealthcareMissingCollectionCaptureSuppressesResponse(t *testing.T) {
	log.InitLogger()
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	ledger, err := healthaudit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(healthcareAccessAudit(ledger))
	e.GET("/api/v2/tasks", func(c *echo.Context) error {
		// A buggy or newly replaced handler fails to provide typed attribution.
		return c.String(http.StatusOK, "Synthetic private task")
	})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v2/tasks", nil))
	if rec.Code != http.StatusServiceUnavailable || rec.Body.Len() != 0 {
		t.Fatalf("uncaptured response admitted: status %d", rec.Code)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "response_admitted") || strings.Contains(string(raw), "Synthetic private task") {
		t.Fatal("audit claimed admission of uncaptured response")
	}
}
