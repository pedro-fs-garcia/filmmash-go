package freezeframe

import (
	"bytes"
	"encoding/json"
	"errors"
	"filmmash/internal/auth"
	"filmmash/internal/middleware"
	"filmmash/internal/view"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
)

const deviceTokenCookie = "freeze_frame_player"

// GetDeviceToken reads the player's device token from its cookie.
func GetDeviceToken(r *http.Request) (uuid.UUID, bool) {
	cookie, err := r.Cookie(deviceTokenCookie)
	if err != nil {
		return uuid.Nil, false
	}
	token, err := uuid.Parse(cookie.Value)
	if err != nil || token == uuid.Nil {
		return uuid.Nil, false
	}
	return token, true
}

func SetDeviceTokenCookie(w http.ResponseWriter, r *http.Request, token uuid.UUID) {
	http.SetCookie(w, &http.Cookie{
		Name:     deviceTokenCookie,
		Value:    token.String(),
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   365 * 86400,
	})
}

type SubmitAnswerRequest struct {
	ReelID        int32 `json:"reel_id"`
	AlternativeID int32 `json:"alternative_id"`
	Take          int   `json:"take"`
}

func GetSubmitAnswerRequest(r *http.Request) (SubmitAnswerRequest, error) {
	var req SubmitAnswerRequest
	if r.Header.Get("Content-Type") == "application/json" {
		err := json.NewDecoder(r.Body).Decode(&req)
		return req, err
	}
	reelID, err := strconv.ParseInt(r.FormValue("reel_id"), 10, 32)
	if err != nil {
		return SubmitAnswerRequest{}, err
	}
	alternativeID, err := strconv.ParseInt(r.FormValue("alternative_id"), 10, 32)
	if err != nil {
		return SubmitAnswerRequest{}, err
	}
	take, err := strconv.Atoi(r.FormValue("take"))
	if err != nil {
		return SubmitAnswerRequest{}, err
	}
	return SubmitAnswerRequest{ReelID: int32(reelID), AlternativeID: int32(alternativeID), Take: take}, nil
}

// GetGameDate returns the zero time when no date is requested.
func GetGameDate(r *http.Request) (time.Time, error) {
	value := r.FormValue("date")
	if value == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.DateOnly, value)
}

func (h *Handler) GetRound(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "GetRound"),
		slog.String("request_id", reqID),
	)
	render := func(v RoundView) {
		var buf bytes.Buffer
		if err := view.FreezeFrameDaily.ExecuteTemplate(&buf, "base", v); err != nil {
			log.ErrorContext(ctx, "rendering round", slog.String("error", err.Error()))
			http.Error(w, "Could not display the game. Please try again.", http.StatusInternalServerError)
			return
		}
		if v.Pending || v.Finished {
			// Tells the client to hold on the still before swapping in the results card.
			w.Header().Set("X-FF-Resolve", "1")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = buf.WriteTo(w)
	}

	unavailable := "Today's game is not ready yet. Please check back soon."
	if r.FormValue("date") != "" {
		unavailable = "This day is unavailable. Sign in to access past games, or return to today's game."
	}
	requested, err := GetGameDate(r)
	if err != nil {
		log.WarnContext(ctx, "invalid game date", slog.String("error", err.Error()))
		render(RoundView{Error: unavailable})
		return
	}

	var userID *uuid.UUID
	if session, ok := auth.SessionFromContext(ctx); ok {
		userID = &session.UserID
	}
	g, err := h.service.GetGameForDay(ctx, requested, userID != nil)
	if err != nil {
		switch {
		case errors.Is(err, ErrGameNotAvailableYet), errors.Is(err, ErrArchiveRequiresAccount),
			errors.Is(err, ErrNoGameForDate), errors.Is(err, ErrGameNotReady):
			log.WarnContext(ctx, "game unavailable", slog.String("error", err.Error()))
		default:
			log.ErrorContext(ctx, "loading game", slog.String("error", err.Error()))
		}
		render(RoundView{Error: unavailable})
		return
	}

	token, ok := GetDeviceToken(r)
	if !ok {
		if token, err = uuid.NewRandom(); err != nil {
			log.ErrorContext(ctx, "creating device token", slog.String("error", err.Error()))
			http.Error(w, "Could not resume your game. Please try again.", http.StatusInternalServerError)
			return
		}
		SetDeviceTokenCookie(w, r, token)
	}
	key, err := h.service.ResolvePlayer(ctx, token, userID)
	if err != nil {
		log.ErrorContext(ctx, "resolving player", slog.String("error", err.Error()))
		http.Error(w, "Could not resume your game. Please try again.", http.StatusInternalServerError)
		return
	}

	p, err := h.service.GetPlay(ctx, g, key, userID)
	if err != nil {
		log.ErrorContext(ctx, "loading play", slog.String("error", err.Error()))
		http.Error(w, "Could not resume your game. Please try again.", http.StatusInternalServerError)
		return
	}
	render(roundView(g, p, userID != nil, h.baseURL))
}

func (h *Handler) SubmitAnswer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "SubmitAnswer"),
		slog.String("request_id", reqID),
	)
	render := func(v RoundView) {
		var buf bytes.Buffer
		if err := view.FreezeFrameDaily.ExecuteTemplate(&buf, "base", v); err != nil {
			log.ErrorContext(ctx, "rendering round", slog.String("error", err.Error()))
			http.Error(w, "Could not display the game. Please try again.", http.StatusInternalServerError)
			return
		}
		if v.Pending || v.Finished {
			// Tells the client to hold on the still before swapping in the results card.
			w.Header().Set("X-FF-Resolve", "1")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = buf.WriteTo(w)
	}

	unavailable := "Today's game is not ready yet. Please check back soon."
	if r.FormValue("date") != "" {
		unavailable = "This day is unavailable. Sign in to access past games, or return to today's game."
	}
	requested, err := GetGameDate(r)
	if err != nil {
		log.WarnContext(ctx, "invalid game date", slog.String("error", err.Error()))
		render(RoundView{Error: unavailable})
		return
	}

	var userID *uuid.UUID
	if session, ok := auth.SessionFromContext(ctx); ok {
		userID = &session.UserID
	}
	g, err := h.service.GetGameForDay(ctx, requested, userID != nil)
	if err != nil {
		switch {
		case errors.Is(err, ErrGameNotAvailableYet), errors.Is(err, ErrArchiveRequiresAccount),
			errors.Is(err, ErrNoGameForDate), errors.Is(err, ErrGameNotReady):
			log.WarnContext(ctx, "game unavailable", slog.String("error", err.Error()))
		default:
			log.ErrorContext(ctx, "loading game", slog.String("error", err.Error()))
		}
		render(RoundView{Error: unavailable})
		return
	}

	token, ok := GetDeviceToken(r)
	if !ok {
		if token, err = uuid.NewRandom(); err != nil {
			log.ErrorContext(ctx, "creating device token", slog.String("error", err.Error()))
			http.Error(w, "Could not resume your game. Please try again.", http.StatusInternalServerError)
			return
		}
		SetDeviceTokenCookie(w, r, token)
	}
	key, err := h.service.ResolvePlayer(ctx, token, userID)
	if err != nil {
		log.ErrorContext(ctx, "resolving player", slog.String("error", err.Error()))
		http.Error(w, "Could not resume your game. Please try again.", http.StatusInternalServerError)
		return
	}

	body, err := GetSubmitAnswerRequest(r)
	if err != nil {
		log.WarnContext(ctx, "invalid answer", slog.String("error", err.Error()))
		http.Error(w, "Invalid answer", http.StatusBadRequest)
		return
	}
	p, err := h.service.SubmitTake(ctx, g, key, userID, body.ReelID, body.AlternativeID, body.Take)
	if err != nil {
		log.ErrorContext(ctx, "submitting take", slog.String("error", err.Error()))
		http.Error(w, "Could not save your take. Refresh to resume.", http.StatusInternalServerError)
		return
	}
	render(roundView(g, p, userID != nil, h.baseURL))
}

func (h *Handler) NextRound(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "NextRound"),
		slog.String("request_id", reqID),
	)
	render := func(v RoundView) {
		var buf bytes.Buffer
		if err := view.FreezeFrameDaily.ExecuteTemplate(&buf, "base", v); err != nil {
			log.ErrorContext(ctx, "rendering round", slog.String("error", err.Error()))
			http.Error(w, "Could not display the game. Please try again.", http.StatusInternalServerError)
			return
		}
		if v.Pending || v.Finished {
			// Tells the client to hold on the still before swapping in the results card.
			w.Header().Set("X-FF-Resolve", "1")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = buf.WriteTo(w)
	}

	unavailable := "Today's game is not ready yet. Please check back soon."
	if r.FormValue("date") != "" {
		unavailable = "This day is unavailable. Sign in to access past games, or return to today's game."
	}
	requested, err := GetGameDate(r)
	if err != nil {
		log.WarnContext(ctx, "invalid game date", slog.String("error", err.Error()))
		render(RoundView{Error: unavailable})
		return
	}

	var userID *uuid.UUID
	if session, ok := auth.SessionFromContext(ctx); ok {
		userID = &session.UserID
	}
	g, err := h.service.GetGameForDay(ctx, requested, userID != nil)
	if err != nil {
		switch {
		case errors.Is(err, ErrGameNotAvailableYet), errors.Is(err, ErrArchiveRequiresAccount),
			errors.Is(err, ErrNoGameForDate), errors.Is(err, ErrGameNotReady):
			log.WarnContext(ctx, "game unavailable", slog.String("error", err.Error()))
		default:
			log.ErrorContext(ctx, "loading game", slog.String("error", err.Error()))
		}
		render(RoundView{Error: unavailable})
		return
	}

	token, ok := GetDeviceToken(r)
	if !ok {
		if token, err = uuid.NewRandom(); err != nil {
			log.ErrorContext(ctx, "creating device token", slog.String("error", err.Error()))
			http.Error(w, "Could not resume your game. Please try again.", http.StatusInternalServerError)
			return
		}
		SetDeviceTokenCookie(w, r, token)
	}
	key, err := h.service.ResolvePlayer(ctx, token, userID)
	if err != nil {
		log.ErrorContext(ctx, "resolving player", slog.String("error", err.Error()))
		http.Error(w, "Could not resume your game. Please try again.", http.StatusInternalServerError)
		return
	}

	p, err := h.service.AdvanceReel(ctx, g, key, userID)
	if err != nil {
		log.ErrorContext(ctx, "advancing reel", slog.String("error", err.Error()))
		http.Error(w, "Could not save your take. Refresh to resume.", http.StatusInternalServerError)
		return
	}
	render(roundView(g, p, userID != nil, h.baseURL))
}
