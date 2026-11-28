package film

import (
	"bytes"
	"errors"
	"filmmash/internal/middleware"
	"filmmash/internal/view"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

const (
	defaultLastSeenId     = 0
	defaultLastSeenRating = 9999
	defaultPageSize       = 50
)

type Handler struct {
	logger  *slog.Logger
	service *Service
}

func NewHandler(logger *slog.Logger, service *Service) *Handler {
	return &Handler{
		logger:  logger,
		service: service,
	}
}

func (h *Handler) FilmHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqId := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "FilmHandler"),
		slog.String("request_id", reqId),
	)

	par := chi.URLParam(r, "id")
	id, err := strconv.Atoi(par)
	if err != nil {
		log.WarnContext(ctx, "failed to parse film id param from URL",
			slog.String("error", err.Error()),
			slog.String("raw_id", par),
		)

		http.Error(w, "Invalid Id", http.StatusBadRequest)
		return
	}

	f, err := h.service.GetFilm(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, fmt.Sprintf("Film (id: %v) was not found", id), http.StatusNotFound)
			return
		}

		log.ErrorContext(ctx, "Internal error to get film by id",
			slog.String("error", err.Error()),
		)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	buf := bytes.Buffer{}
	if r.Header.Get("HX-Request") == "true" {
		err = view.TemplateCache["filmModal"].For(ctx).ExecuteTemplate(&buf, "filmModal", f)
	} else {
		err = view.TemplateCache["filmPage"].For(ctx).ExecuteTemplate(&buf, "base", f)
	}
	if err != nil {
		log.ErrorContext(ctx, "Failed to render HTML template",
			slog.String("error", err.Error()),
		)
		http.Error(w, "Error mounting html file", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = buf.WriteTo(w)
}

func (h *Handler) FilmsListHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqId := middleware.GetRequestID(ctx)
	log := h.logger.With(slog.String("method", "FilmsListHandler"), slog.String("request_id", reqId))

	lastSeenId, err := strconv.Atoi(r.FormValue("last_seen_id"))
	if err != nil {
		lastSeenId = defaultLastSeenId
	}
	lastSeenRating, err := strconv.ParseFloat(r.FormValue("last_seen_rating"), 64)
	if err != nil {
		lastSeenRating = defaultLastSeenRating
	}
	size, err := strconv.Atoi(r.FormValue("size"))
	if err != nil {
		size = defaultPageSize
	}

	pars := PaginationParameters{
		LastSeenId:     lastSeenId,
		LastSeenRating: lastSeenRating,
		Size:           size,
	}

	resp, err := h.service.GetFilmsPaginatedByRating(ctx, pars)
	if err != nil {
		log.ErrorContext(ctx, "Failed to get films", slog.String("error", err.Error()))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	buf := bytes.Buffer{}
	if r.Header.Get("HX-Request") == "true" {
		err = view.TemplateCache["filmListItems"].For(ctx).ExecuteTemplate(&buf, "filmListItems", resp)
	} else {
		err = view.TemplateCache["filmListPage"].For(ctx).ExecuteTemplate(&buf, "base", resp)
	}
	if err != nil {
		log.ErrorContext(ctx, "Failed to render HTML template", slog.String("error", err.Error()))
		http.Error(w, "Error mounting HTML file", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = buf.WriteTo(w)
}

func (h *Handler) SearchFilmsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqId := middleware.GetRequestID(ctx)
	log := h.logger.With(slog.String("method", "SearchFilmsHandler"), slog.String("request_id", reqId))

	search := strings.TrimSpace(r.FormValue("film_name"))
	if len(search) < 3 {
		http.Error(w, "Search parameters should have at least three letters", http.StatusBadRequest)
		return
	}

	resp, err := h.service.SearchFilmByName(ctx, search)
	if err != nil {
		log.ErrorContext(ctx, "Failed to search films by name", slog.String("error", err.Error()))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	buf := bytes.Buffer{}
	err = view.TemplateCache["filmSearchResults"].For(ctx).ExecuteTemplate(&buf, "filmSearchResults", resp)
	if err != nil {
		log.ErrorContext(ctx, "Failed to render HTML template", slog.String("error", err.Error()))
		http.Error(w, "Error mounting HTML file", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = buf.WriteTo(w)
}
