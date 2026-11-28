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
	"time"

	"github.com/google/uuid"
)

type Handler struct {
	logger *slog.Logger
	votes  *vote.ListVotesUC
	games  *freezeframe.Service
}

func NewHandler(logger *slog.Logger, votes *vote.ListVotesUC, games *freezeframe.Service) *Handler {
	return &Handler{logger: logger, votes: votes, games: games}
}

func (h *Handler) HistoryHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(slog.String("method", "HistoryHandler"), slog.String("request_id", reqID))

	session, ok := auth.SessionFromContext(ctx)
	if !ok {
		log.ErrorContext(ctx, "no session on a route that requires an account")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	votes, err := h.votes.ListMyVotes(ctx, session.UserID)
	if err != nil {
		log.ErrorContext(ctx, "listing user's votes", slog.String("error", err.Error()))
		http.Error(w, "Could not load history", http.StatusInternalServerError)
		return
	}

	var deviceToken *uuid.UUID
	if token, ok := freezeframe.GetDeviceToken(r); ok {
		deviceToken = &token
	}
	days, streak, err := h.games.GetUserHistory(ctx, session.UserID, deviceToken)
	if err != nil {
		log.ErrorContext(ctx, "loading freeze frame history", slog.String("error", err.Error()))
		http.Error(w, "Could not load history", http.StatusInternalServerError)
		return
	}

	v := buildView(votes, days, streak, time.Now())
	var buf bytes.Buffer
	if err := view.History.For(ctx).ExecuteTemplate(&buf, "base", v); err != nil {
		log.ErrorContext(ctx, "render history", slog.String("error", err.Error()))
		http.Error(w, "Could not display this page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}
