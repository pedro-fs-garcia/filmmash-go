package freezeframe

import (
	"bytes"
	"errors"
	"filmmash/internal/database"
	"filmmash/internal/middleware"
	"filmmash/internal/view"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

type CuratedFilm struct {
	ID          int32
	Title       string
	Year        int
	Frames      int
	Ranks       int
	Schedulable bool
}
type CuratedFrame struct {
	ID       int32
	Path     string
	Order    int
	Approved bool
}
type CurationView struct {
	Films         []CuratedFilm
	Frames        []CuratedFrame
	SelectedID    int32
	SelectedTitle string
	CoveredDays   int
	Message       string
	Today         string
}

type CurationPageRequest struct {
	FilmID  int32
	Message string
}

func GetCurationPageRequest(r *http.Request) (CurationPageRequest, error) {
	query := r.URL.Query()
	req := CurationPageRequest{Message: query.Get("message")}
	if raw := query.Get("film_id"); raw != "" {
		filmID, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return CurationPageRequest{}, err
		}
		req.FilmID = int32(filmID)
	}
	return req, nil
}

func (h *Handler) CurationPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "CurationPage"),
		slog.String("request_id", reqID),
	)

	body, err := GetCurationPageRequest(r)
	if err != nil {
		log.WarnContext(ctx, "invalid curation page request", slog.String("error", err.Error()))
		http.Error(w, "Invalid film", http.StatusBadRequest)
		return
	}

	curation, err := h.service.GetCuration(ctx, body.FilmID)
	if err != nil {
		log.ErrorContext(ctx, "loading curation", slog.String("error", err.Error()))
		http.Error(w, "Could not load curation", http.StatusInternalServerError)
		return
	}

	v := CurationView{
		Films:         curation.Films,
		Frames:        curation.Frames,
		SelectedID:    body.FilmID,
		SelectedTitle: curation.SelectedTitle,
		CoveredDays:   curation.CoveredDays,
		Message:       body.Message,
		Today:         gameDay(time.Now()).Format("2006-01-02"),
	}
	var buf bytes.Buffer
	if err = view.FreezeFrameAdmin.ExecuteTemplate(&buf, "base", v); err != nil {
		log.ErrorContext(ctx, "rendering curation page", slog.String("error", err.Error()))
		http.Error(w, "Could not display curation", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

type ImportBackdropsRequest struct {
	FilmID int32
}

func GetImportBackdropsRequest(r *http.Request) (ImportBackdropsRequest, error) {
	if err := r.ParseForm(); err != nil {
		return ImportBackdropsRequest{}, err
	}
	filmID, err := strconv.ParseInt(r.FormValue("film_id"), 10, 32)
	if err != nil {
		return ImportBackdropsRequest{}, err
	}
	return ImportBackdropsRequest{FilmID: int32(filmID)}, nil
}

func (h *Handler) ImportBackdrops(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "ImportBackdrops"),
		slog.String("request_id", reqID),
	)

	body, err := GetImportBackdropsRequest(r)
	if err != nil {
		log.WarnContext(ctx, "invalid import request", slog.String("error", err.Error()))
		http.Error(w, "Choose a catalogue film", http.StatusBadRequest)
		return
	}

	if err = h.service.ImportBackdrops(ctx, body.FilmID); err != nil {
		switch {
		case errors.Is(err, ErrInvalidFilmID), errors.Is(err, ErrUnknownFilm):
			log.WarnContext(ctx, "film not in catalogue", slog.String("error", err.Error()))
			http.Error(w, "Choose a catalogue film", http.StatusBadRequest)
		case errors.Is(err, ErrTMDBUnavailable):
			log.ErrorContext(ctx, "fetching backdrops from tmdb", slog.String("error", err.Error()))
			http.Error(w, "TMDB could not provide frames. Please try again.", http.StatusBadGateway)
		default:
			log.ErrorContext(ctx, "importing frames", slog.String("error", err.Error()))
			http.Error(w, "Could not import frames", http.StatusInternalServerError)
		}
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/freezeframe?film_id=%d&message=Frames+imported.+Review+before+approving.", body.FilmID), http.StatusSeeOther)
}

type SaveCurationRequest struct {
	FilmID   int32
	Reviewed bool
	Orders   map[int32]int16
}

func GetSaveCurationRequest(r *http.Request) (SaveCurationRequest, error) {
	if err := r.ParseForm(); err != nil {
		return SaveCurationRequest{}, err
	}
	filmID, err := strconv.ParseInt(r.FormValue("film_id"), 10, 32)
	if err != nil {
		return SaveCurationRequest{}, err
	}
	orders := map[int32]int16{}
	for key, values := range r.PostForm {
		var frameID int32
		if _, err := fmt.Sscanf(key, "order_%d", &frameID); err != nil {
			continue
		}
		order, err := strconv.ParseInt(values[0], 10, 16)
		if err != nil {
			return SaveCurationRequest{}, err
		}
		if order == 0 {
			continue
		}
		orders[frameID] = int16(order)
	}
	return SaveCurationRequest{
		FilmID:   int32(filmID),
		Reviewed: r.FormValue("reviewed") == "yes",
		Orders:   orders,
	}, nil
}

func (h *Handler) SaveCuration(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "SaveCuration"),
		slog.String("request_id", reqID),
	)

	body, err := GetSaveCurationRequest(r)
	if err != nil {
		log.WarnContext(ctx, "invalid curation request", slog.String("error", err.Error()))
		http.Error(w, "Invalid curation", http.StatusBadRequest)
		return
	}

	if err = h.service.SaveCuration(ctx, body.FilmID, body.Reviewed, body.Orders); err != nil {
		switch {
		case errors.Is(err, ErrFramesNotReviewed):
			log.WarnContext(ctx, "frames not reviewed", slog.String("error", err.Error()))
			http.Error(w, "Confirm that frames contain no titles, credits or answer-revealing text", http.StatusBadRequest)
		case errors.Is(err, ErrInvalidDifficulty):
			log.WarnContext(ctx, "invalid difficulty", slog.String("error", err.Error()))
			http.Error(w, "Positions must be between 1 and 4", http.StatusBadRequest)
		case errors.Is(err, ErrUnknownFilm):
			log.WarnContext(ctx, "unknown film", slog.String("error", err.Error()))
			http.Error(w, "Unknown film", http.StatusBadRequest)
		case errors.Is(err, ErrFrameNotInFilm):
			log.WarnContext(ctx, "frame not in film", slog.String("error", err.Error()))
			http.Error(w, "Each selected frame must belong to this film", http.StatusBadRequest)
		default:
			log.ErrorContext(ctx, "saving curation", slog.String("error", err.Error()))
			http.Error(w, "Could not save curation", http.StatusInternalServerError)
		}
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/freezeframe?film_id=%d&message=Curation+saved.", body.FilmID), http.StatusSeeOther)
}

type ScheduleGameRequest struct {
	Date    time.Time `json:"date"`
	FilmIDS []int32   `json:"film_ids"`
}

func GetScheduleGameRequest(r *http.Request) (ScheduleGameRequest, error) {
	if err := r.ParseForm(); err != nil {
		return ScheduleGameRequest{}, err
	}
	date, err := time.Parse(time.DateOnly, r.FormValue("date"))
	if err != nil {
		return ScheduleGameRequest{}, err
	}
	ids := r.PostForm["film_id"]
	filmIDs := make([]int32, len(ids))
	for i, id := range ids {
		filmID, err := strconv.ParseInt(id, 10, 32)
		if err != nil {
			return ScheduleGameRequest{}, err
		}
		filmIDs[i] = int32(filmID)
	}
	return ScheduleGameRequest{Date: date, FilmIDS: filmIDs}, nil
}

func (h *Handler) ScheduleGame(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "ScheduleGame"),
		slog.String("request_id", reqID),
	)

	body, err := GetScheduleGameRequest(r)
	if err != nil {
		log.WarnContext(ctx, "invalid schedule request", slog.String("error", err.Error()))
		http.Error(w, "Invalid schedule", http.StatusBadRequest)
		return
	}

	if _, err = h.service.ScheduleGame(ctx, body.Date, body.FilmIDS); err != nil {
		var invalid *ValidationError
		switch {
		case errors.Is(err, ErrPastDate):
			log.WarnContext(ctx, "date in the past", slog.String("error", err.Error()))
			http.Error(w, "Choose today or a future date", http.StatusBadRequest)
		case errors.Is(err, ErrInvalidFilmID), errors.Is(err, ErrRepeatedFilm):
			log.WarnContext(ctx, "invalid film selection", slog.String("error", err.Error()))
			http.Error(w, "Choose five different films", http.StatusBadRequest)
		case errors.Is(err, ErrUnknownFilm):
			log.WarnContext(ctx, "unknown film", slog.String("error", err.Error()))
			http.Error(w, "Unknown film", http.StatusBadRequest)
		case errors.As(err, &invalid):
			log.WarnContext(ctx, "invalid game", slog.String("error", err.Error()))
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, database.ErrDuplicateEntry):
			log.WarnContext(ctx, "day already scheduled", slog.String("error", err.Error()))
			http.Error(w, "That day already has a game", http.StatusConflict)
		default:
			log.ErrorContext(ctx, "scheduling game", slog.String("error", err.Error()))
			http.Error(w, "Could not schedule", http.StatusInternalServerError)
		}
		return
	}
	http.Redirect(w, r, "/admin/freezeframe?message=Daily+game+scheduled.", http.StatusSeeOther)
}
