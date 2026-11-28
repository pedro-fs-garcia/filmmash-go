package auth_test

import (
	"context"
	"filmmash/internal/auth"
	"filmmash/internal/database"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newAccountSession(t *testing.T, ctx context.Context, roles []string, expiresAt time.Time) (uuid.UUID, string) {
	t.Helper()
	var userID uuid.UUID
	err := testPool.QueryRow(ctx, `INSERT INTO users (idp_sub) VALUES ($1) RETURNING id`, "access-"+uuid.NewString()).
		Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	token := uuid.NewString()
	if roles == nil {
		roles = []string{}
	}
	_, err = testPool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, roles, expires_at) VALUES ($1, $2, $3, $4)`,
		auth.Sha256Hash(token), userID, roles, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(context.Background(), `DELETE FROM sessions WHERE user_id = $1`, userID)
		_, _ = testPool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})
	return userID, token
}

func serve(h http.Handler, target string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(token string) *http.Cookie {
	return &http.Cookie{Name: "session", Value: token}
}

func newAuthService() *auth.Service {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return auth.NewService(logger, nil, auth.NewRepository(testPool), database.NewTxManager(testPool))
}

var ok = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("ok"))
})

func TestSessionCtxOnlyTrustsLiveSessions(t *testing.T) {
	ctx := context.Background()
	userID, live := newAccountSession(t, ctx, nil, time.Now().Add(time.Hour))
	_, expired := newAccountSession(t, ctx, nil, time.Now().Add(-time.Hour))

	var got *auth.Session
	h := newAuthService().SessionCtx(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = nil
		if s, found := auth.SessionFromContext(r.Context()); found {
			got = &s
		}
	}))

	cases := []struct {
		name    string
		cookies []*http.Cookie
		want    bool
	}{
		{"no cookie", nil, false},
		{"unknown token", []*http.Cookie{sessionCookie(uuid.NewString())}, false},
		{"expired session", []*http.Cookie{sessionCookie(expired)}, false},
		{"live session", []*http.Cookie{sessionCookie(live)}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			serve(h, "/", c.cookies...)
			if (got != nil) != c.want {
				t.Fatalf("session attached = %v, want %v", got != nil, c.want)
			}
			if c.want && got.UserID != userID {
				t.Fatalf("session user = %s, want %s", got.UserID, userID)
			}
		})
	}
}

func TestRequireAccountRedirectsAnonymousVisitors(t *testing.T) {
	ctx := context.Background()
	_, live := newAccountSession(t, ctx, nil, time.Now().Add(time.Hour))
	_, expired := newAccountSession(t, ctx, nil, time.Now().Add(-time.Hour))
	h := newAuthService().SessionCtx(auth.RequireAccount(ok))

	for name, cookies := range map[string][]*http.Cookie{
		"anonymous":       nil,
		"expired session": {sessionCookie(expired)},
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(h, "/ui/history?tab=votes", cookies...)
			want := "/auth/login?next=" + url.QueryEscape("/ui/history?tab=votes")
			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
				t.Fatalf("got %d to %q, want %d to %q",
					rec.Code, rec.Header().Get("Location"), http.StatusSeeOther, want)
			}
		})
	}

	t.Run("signed in", func(t *testing.T) {
		if rec := serve(h, "/ui/history", sessionCookie(live)); rec.Code != http.StatusOK {
			t.Fatalf("got %d, want %d", rec.Code, http.StatusOK)
		}
	})
}

func TestRequiresRoleChecksTheSessionRole(t *testing.T) {
	ctx := context.Background()
	_, player := newAccountSession(t, ctx, []string{"player", "voter"}, time.Now().Add(time.Hour))
	_, admin := newAccountSession(t, ctx, []string{"admin"}, time.Now().Add(time.Hour))
	h := newAuthService().SessionCtx(auth.RequiresRole("admin")(ok))

	cases := []struct {
		name    string
		cookies []*http.Cookie
		want    int
	}{
		{"anonymous", nil, http.StatusUnauthorized},
		{"non-admin", []*http.Cookie{sessionCookie(player)}, http.StatusForbidden},
		{"non-admin with the UI admin cookie", []*http.Cookie{
			sessionCookie(player), {Name: "user_admin", Value: "1"},
		}, http.StatusForbidden},
		{"admin", []*http.Cookie{sessionCookie(admin)}, http.StatusOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if rec := serve(h, "/admin/freezeframe", c.cookies...); rec.Code != c.want {
				t.Fatalf("got %d, want %d", rec.Code, c.want)
			}
		})
	}
}

func TestLoginRejectsOffsiteReturnPaths(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := auth.NewHandler(logger, nil, nil, nil, auth.NewHandlerConfig("/ui", "/ui/films", ""))

	for _, next := range []string{
		"https://evil.example/", "//evil.example/", "evil.example", "/\\evil.example", "/\t/evil.example",
	} {
		t.Run(next, func(t *testing.T) {
			rec := serve(http.HandlerFunc(h.LoginHandler), "/auth/login?next="+url.QueryEscape(next))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("got %d, want %d", rec.Code, http.StatusBadRequest)
			}
		})
	}
}
