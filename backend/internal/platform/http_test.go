package platform

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestLoggingAndRecoveryDoNotExposeRequestData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	r := gin.New()
	r.Use(RequestLogger(logger), Recovery(logger))
	r.GET("/users/:id", func(c *gin.Context) { panic("private panic text") })
	req := httptest.NewRequest(http.MethodGet, "/users/private-id?token=secret-query", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	req.Header.Set("X-Request-ID", "request-123")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError || w.Header().Get("X-Request-ID") != "request-123" {
		t.Fatalf("unexpected response: %d %v", w.Code, w.Header())
	}
	output := logs.String()
	for _, secret := range []string{"private-id", "secret-query", "secret-token", "private panic text"} {
		if strings.Contains(output, secret) {
			t.Fatalf("log exposed %q", secret)
		}
	}
	if !strings.Contains(output, "/users/:id") || !strings.Contains(output, "request-123") {
		t.Fatalf("missing route or request ID: %s", output)
	}
}

func TestInvalidRequestIDIsReplaced(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	r := gin.New()
	r.Use(RequestLogger(slog.New(slog.NewJSONHandler(&logs, nil))))
	r.GET("/", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "contains spaces")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if id := w.Header().Get("X-Request-ID"); !validRequestID(id) || id == "contains spaces" {
		t.Fatalf("invalid generated ID: %q", id)
	}
}
