package web_test

import (
	"filmmash/internal/auth"
	"filmmash/internal/metrics"
	"filmmash/internal/web"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestLogoutOnlyAcceptsPost(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authHandler := auth.NewHandler(logger, nil, nil, nil, auth.NewHandlerConfig("/ui", "/ui/films", ""))
	router := web.NewRouter(logger, metrics.NewHttp(prometheus.NewRegistry()), nil, authHandler,
		nil, nil, nil, nil, nil, nil)

	get := httptest.NewRecorder()
	router.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/auth/logout", nil))
	if get.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /auth/logout = %d, want %d", get.Code, http.StatusMethodNotAllowed)
	}

	post := httptest.NewRecorder()
	router.ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/auth/logout", nil))
	if post.Code != http.StatusSeeOther || post.Header().Get("Location") != "/ui/films" {
		t.Fatalf("POST /auth/logout = %d to %q, want %d to %q",
			post.Code, post.Header().Get("Location"), http.StatusSeeOther, "/ui/films")
	}
}
