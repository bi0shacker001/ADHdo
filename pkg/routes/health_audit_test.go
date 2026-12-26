package routes

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"github.com/labstack/echo/v5"
)

func TestHealthResponseSuppressesSensitiveBodyWhenAuditFails(t *testing.T) {
	rec := httptest.NewRecorder()
	e := echo.New()
	r := echo.NewResponse(rec,e.Logger)
	w := &healthResponseWriter{ResponseWriter:rec,response:r,record:func(int) error {return errors.New("synthetic sink failure")}}
	w.Header().Set("Set-Cookie","secret")
	w.Header().Set("Content-Length","15")
	w.WriteHeader(http.StatusOK)
	if _,err := w.Write([]byte("synthetic secret")); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusServiceUnavailable || rec.Body.Len() != 0 || rec.Header().Get("Set-Cookie") != "" {
		t.Fatal("failed audit allowed sensitive response")
	}
}
