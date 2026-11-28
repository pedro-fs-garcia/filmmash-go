package auth

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"time"
)

type ctxKey struct{ name string }

var userCtxKey = ctxKey{"authUser"}

func (s *Service) SessionMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil {
			next(w, r)
			return
		}
		tokenHash := Sha256Hash(cookie.Value)
		session, err := s.repository.GetByTokenHash(r.Context(), tokenHash)
		if err != nil {
			next(w, r)
			return
		}
		if time.Now().After(session.ExpiresAt) {
			next(w, r)
			return
		}

		ctx := context.WithValue(r.Context(), userCtxKey, session)
		next(w, r.WithContext(ctx))
	}
}

func (s *Service) SessionCtx(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		session, err := s.repository.GetByTokenHash(r.Context(), Sha256Hash(cookie.Value))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		if time.Now().After(session.ExpiresAt) {
			next.ServeHTTP(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), userCtxKey, session)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func SessionFromContext(ctx context.Context) (Session, bool) {
	session, ok := ctx.Value(userCtxKey).(Session)
	return session, ok
}

// RequireAccount redirects to login, returning to the current page, when there is no session.
func RequireAccount(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := SessionFromContext(r.Context()); !ok {
			http.Redirect(w, r, "/auth/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequiresRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			session, ok := SessionFromContext(r.Context())
			if !ok {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if !slices.Contains(session.Roles, role) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func RequiresAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, ok := SessionFromContext(r.Context())
		if !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if !slices.Contains(session.Roles, "admin") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
