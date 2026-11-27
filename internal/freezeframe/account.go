package freezeframe

import (
	"bytes"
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
}
type Leader struct {
	Rank  int
	Name  string
	Score int
	Games int
}
type AccountView struct {
	Title   string
	Leaders []Leader
	Date    string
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

	v := AccountView{Title: "Today's leaderboard", Date: board.Day.Format(time.DateOnly), Leaders: board.Leaders}
	if overall {
		v.Title = "Overall leaderboard"
	}
	var buf bytes.Buffer
	if err = view.FreezeFrameAccount.ExecuteTemplate(&buf, "base", v); err != nil {
		log.ErrorContext(ctx, "rendering leaderboard", slog.String("error", err.Error()))
		http.Error(w, "Could not display this page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}
