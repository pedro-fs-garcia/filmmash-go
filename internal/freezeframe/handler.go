// Package freezeframe serves the frame-guessing game: a still lifted from a
// film, and a handful of titles to pick between.
package freezeframe

import (
	"encoding/json"
	"errors"
	"filmmash/internal/database"
	"filmmash/internal/middleware"
	"log/slog"
	"net/http"
)

type Handler struct {
	logger  *slog.Logger
	service *Service
	baseURL string
}

func NewHandler(logger *slog.Logger, service *Service, baseURL string) *Handler {
	return &Handler{logger: logger, service: service, baseURL: baseURL}
}

func (h *Handler) CreateGame(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "CreateGame"),
		slog.String("request_id", reqID),
	)

	var game Game
	if err := json.NewDecoder(r.Body).Decode(&game); err != nil {
		log.WarnContext(ctx, "could not parse request body into a game", slog.String("error", err.Error()))
		http.Error(w, "request body must be a valid game", http.StatusBadRequest)
		return
	}

	if err := h.service.CreateGame(ctx, &game); err != nil {
		var invalid *ValidationError
		switch {
		case errors.As(err, &invalid):
			log.WarnContext(ctx, "invalid game", slog.String("error", err.Error()))
			http.Error(w, "request body must be a valid game: "+err.Error(), http.StatusBadRequest)
		case errors.Is(err, ErrFramesNotCurated):
			log.WarnContext(ctx, "frames not curated", slog.String("error", err.Error()))
			http.Error(w, "each reel requires four approved frames in curated order", http.StatusBadRequest)
		case errors.Is(err, database.ErrDuplicateEntry):
			log.WarnContext(ctx, "day already has a game", slog.String("error", err.Error()))
			http.Error(w, "game already exists", http.StatusConflict)
		case errors.Is(err, database.ErrInvalidInput), errors.Is(err, database.ErrMissingData):
			log.WarnContext(ctx, "invalid game data", slog.String("error", err.Error()))
			http.Error(w, "invalid input value", http.StatusBadRequest)
		default:
			log.ErrorContext(ctx, "creating game", slog.String("error", err.Error()))
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("content-type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(game); err != nil {
		log.ErrorContext(ctx, "encoding created game", slog.String("error", err.Error()))
	}
}

func (h *Handler) GetTodaysGame(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "GetTodaysGame"),
		slog.String("request_id", reqID),
	)

	game, err := h.service.GetTodaysGame(ctx)
	if err != nil {
		if errors.Is(err, ErrNoGameForDate) || errors.Is(err, ErrGameNotReady) {
			log.WarnContext(ctx, "no game available today", slog.String("error", err.Error()))
			http.Error(w, "no games available today", http.StatusNotFound)
			return
		}
		log.ErrorContext(ctx, "loading today's game", slog.String("error", err.Error()))
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("content-type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(game); err != nil {
		log.ErrorContext(ctx, "encoding today's game", slog.String("error", err.Error()))
	}
}
