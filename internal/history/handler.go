// Package history renders the account page: duel votes and Freeze Frame plays.
package history

import (
	"bytes"
	"filmmash/internal/auth"
	"filmmash/internal/freezeframe"
	"filmmash/internal/middleware"
	"filmmash/internal/view"
	"filmmash/internal/vote"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

type Handler struct {
	logger *slog.Logger
	votes  *vote.ListVotesUC
	games  *freezeframe.Handler
}

func NewHandler(logger *slog.Logger, votes *vote.ListVotesUC, games *freezeframe.Handler) *Handler {
	return &Handler{logger: logger, votes: votes, games: games}
}

func (h *Handler) HistoryHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(slog.String("method", "HistoryHandler"), slog.String("request_id", reqID))

	session, ok := auth.SessionFromContext(ctx)
	if !ok {
		http.Redirect(w, r, "/auth/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}

	votes, err := h.votes.ListMyVotes(ctx, session.UserID)
	if err != nil {
		log.ErrorContext(ctx, "listing user's votes", slog.String("error", err.Error()))
		http.Error(w, "Could not load history", http.StatusInternalServerError)
		return
	}

	days, streak, err := h.games.GetUserHistory(w, r, session.UserID)
	if err != nil {
		log.ErrorContext(ctx, "loading freeze frame history", slog.String("error", err.Error()))
		http.Error(w, "Could not load history", http.StatusInternalServerError)
		return
	}

	v := buildView(votes, days, streak, time.Now())
	var buf bytes.Buffer
	if err := view.History.ExecuteTemplate(&buf, "base", v); err != nil {
		log.ErrorContext(ctx, "render history", slog.String("error", err.Error()))
		http.Error(w, "Could not display this page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}
