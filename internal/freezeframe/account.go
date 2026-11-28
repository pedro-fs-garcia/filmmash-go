package freezeframe

import (
	"bytes"
	"filmmash/internal/film"
	"filmmash/internal/middleware"
	"filmmash/internal/view"
	"log/slog"
	"net/http"
	"time"
)

type ArchiveDay struct {
	Date     string
	Score    int
	Finished bool
	Started  bool
	Outcomes []Outcome
	Answers  []film.Film
}
type Leader struct {
	Rank  int
	Alias string
	Score int
	Games int
}
type AccountView struct {
	TitleKey string
	Leaders  []Leader
	Date     string
}

func (h *Handler) Leaderboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "Leaderboard"),
		slog.String("request_id", reqID),
	)

	overall := r.URL.Query().Get("period") == "overall"
	board, err := h.service.GetLeaderboard(ctx, overall)
	if err != nil {
		log.ErrorContext(ctx, "loading leaderboard", slog.String("error", err.Error()))
		http.Error(w, "Could not load leaderboard", http.StatusInternalServerError)
		return
	}

	v := AccountView{TitleKey: "ff.leaderboard.today", Date: board.Day.Format(time.DateOnly), Leaders: board.Leaders}
	if overall {
		v.TitleKey = "ff.leaderboard.overall"
	}
	var buf bytes.Buffer
	if err = view.FreezeFrameAccount.For(ctx).ExecuteTemplate(&buf, "base", v); err != nil {
		log.ErrorContext(ctx, "rendering leaderboard", slog.String("error", err.Error()))
		http.Error(w, "Could not display this page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}
