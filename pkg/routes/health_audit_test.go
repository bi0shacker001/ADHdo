package routes

import (
	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"
	"errors"
	"github.com/labstack/echo/v5"
	"net/http"
	"net/http/httptest"
	"testing"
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
