package web

import (
	"filmmash/internal/admin"
	"filmmash/internal/auth"
	"filmmash/internal/duel"
	"filmmash/internal/film"
	"filmmash/internal/freezeframe"
	"filmmash/internal/history"
	"filmmash/internal/i18n"
	"filmmash/internal/metrics"
	"filmmash/internal/middleware"
	"filmmash/internal/vote"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

func NewRouter(
	logger *slog.Logger,
	HTTPMetrics *metrics.HttpMetrics,
	authService *auth.Service,
	authHandler *auth.Handler,
	filmHandler *film.Handler,
	duelHandler *duel.Handler,
	voteHandler *vote.Handler,
	adminHandler *admin.Handler,
	freezeFrameHandler *freezeframe.Handler,
	historyHandler *history.Handler,
) *chi.Mux {
	router := chi.NewRouter()

	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	router.Group(func(r chi.Router) {
		r.Use(chimiddleware.ClientIPFromHeader("X-Real-IP"))
		r.Use(middleware.RequestID)
		r.Use(middleware.ResponseLogger(logger))
		r.Use(HTTPMetrics.MetricsMiddleware)
		r.Use(middleware.Recoverer(logger))
		r.Use(i18n.Middleware)

		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/ui", http.StatusFound)
		})

		r.Route("/auth", func(r chi.Router) {
			r.Get("/login", authHandler.LoginHandler)
			r.Get("/callback", authHandler.CallbackHandler)
			r.Post("/logout", authHandler.LogoutHandler)
		})

		r.Route("/ui", func(r chi.Router) {
			r.Get("/", duelHandler.DuelHandler)
			r.Get("/films", filmHandler.FilmsListHandler)
			r.Get("/films/search", filmHandler.SearchFilmsHandler)
			r.Get("/film/{id}", filmHandler.FilmHandler)
			r.Get("/film/votes/{film_id}", voteHandler.ListFilmVotes)
			r.With(authService.SessionCtx, auth.RequireAccount).Get("/history", historyHandler.HistoryHandler)
			r.Get("/my_votes", redirectTo("/ui/history"))

			r.Route("/freezeframe", func(r chi.Router) {
				r.Use(authService.SessionCtx)
				r.Get("/", freezeFrameHandler.GetRound)
				r.Post("/submit_answer", freezeFrameHandler.SubmitAnswer)
				r.Post("/next", freezeFrameHandler.NextRound)
				r.Get("/history", redirectTo("/ui/history"))
				r.With(auth.RequireAccount).Get("/leaderboard", freezeFrameHandler.Leaderboard)
			})
			r.Get("/freeze_frame", func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/ui/freezeframe/", http.StatusMovedPermanently)
			})

			r.Post(
				"/duel/{duel_id}/result",
				authService.SessionMiddleware(voteHandler.DuelResultHandler),
			)
			r.Get("/duel/from/{film_id}", duelHandler.DuelFromFilm)
		})

		r.Route("/api", func(r chi.Router) {
			r.Use(authService.SessionCtx)
			r.Use(auth.RequiresRole("admin"))
			r.Post("/freezeframe", freezeFrameHandler.CreateGame)
			r.Get("/game", freezeFrameHandler.GetTodaysGame)
		})

		r.Route("/admin", func(r chi.Router) {
			r.Use(authService.SessionCtx)
			r.Use(auth.RequiresRole("admin"))
			r.Get("/", adminHandler.ListUsersPaginatedHandler)
			r.Get("/users", adminHandler.ListUsersPaginatedHandler)
			r.Get("/films/search", adminHandler.SearchFilmOnTmdbHandler)
			r.Post("/films/insert_from_tmdb/{id}", adminHandler.AddTmdbFilmHandler)
			r.Get("/freezeframe", freezeFrameHandler.CurationPage)
			r.Get("/freezeframe/films", freezeFrameHandler.SearchCurationFilms)
			r.Get("/freezeframe/films/{film_id}", freezeFrameHandler.FilmCurationPage)
			r.Post("/freezeframe/films/{film_id}/import", freezeFrameHandler.ImportBackdrops)
			r.Post("/freezeframe/films/{film_id}/curation", freezeFrameHandler.SaveCuration)
			r.Get("/freezeframe/schedule", freezeFrameHandler.SchedulePage)
			r.Post("/freezeframe/schedule", freezeFrameHandler.ScheduleGame)
		})

		r.Route("/user", func(r chi.Router) {
			r.Use(authService.SessionCtx)
			r.Get("/console", authHandler.UserConsoleHandler)
		})
	})

	return router
}

func redirectTo(target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusMovedPermanently)
	}
}
