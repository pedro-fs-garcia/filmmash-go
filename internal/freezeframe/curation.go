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
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
)

type CuratedFilm struct {
	ID          int32
	Title       string
	Year        int
	Imported    int
	Approved    int
	Ranks       int
	Schedulable bool
}

func (f CuratedFilm) Status() string {
	switch {
	case f.Schedulable:
		return "Ready to schedule"
	case f.Imported == 0:
		return "No stills imported"
	default:
		return fmt.Sprintf("%d of %d difficulties", f.Ranks, FramesPerReel)
	}
}

type CuratedFrame struct {
	ID       int32
	Path     string
	Order    int
	Approved bool
}

type CurationIndexView struct {
	InProgress []CuratedFilm
	Ready      []CuratedFilm
	Message    string
	Error      string
}

type CurationResultsView struct {
	Search string
	Films  []CuratedFilm
}

type RankCoverage struct {
	Rank    int
	Label   string
	Covered bool
}

type FilmCurationView struct {
	ID          int32
	Title       string
	Year        int
	Frames      []CuratedFrame
	Ranks       []RankCoverage
	Missing     []int
	Schedulable bool
	Message     string
	Error       string
}

type ScheduleDayView struct {
	Date      string
	Label     string
	Today     bool
	Selected  bool
	Scheduled bool
	Titles    []string
}

type ScheduleView struct {
	Days       []ScheduleDayView
	Selected   *ScheduleDayView
	ReadyFilms []CuratedFilm
	Reels      []int
	Message    string
	Error      string
}

var notInCatalogueURL = "/admin/freezeframe?" + url.Values{"error": {"That film is not in the catalogue."}}.Encode()

func parseFilmID(r *http.Request) (int32, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "film_id"), 10, 32)
	if err != nil {
		return 0, err
	}
	return int32(id), nil
}

func (h *Handler) CurationPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "CurationPage"),
		slog.String("request_id", reqID),
	)

	films, err := h.service.ListCurationFilms(ctx)
	if err != nil {
		log.ErrorContext(ctx, "listing curation films", slog.String("error", err.Error()))
		http.Error(w, "Could not load curation", http.StatusInternalServerError)
		return
	}

	v := CurationIndexView{Message: r.URL.Query().Get("message"), Error: r.URL.Query().Get("error")}
	for _, f := range films {
		if f.Schedulable {
			v.Ready = append(v.Ready, f)
		} else {
			v.InProgress = append(v.InProgress, f)
		}
	}
	var buf bytes.Buffer
	if err = view.FreezeFrameCuration.For(ctx).ExecuteTemplate(&buf, "base", v); err != nil {
		log.ErrorContext(ctx, "rendering curation page", slog.String("error", err.Error()))
		http.Error(w, "Could not display curation", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

func (h *Handler) SearchCurationFilms(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "SearchCurationFilms"),
		slog.String("request_id", reqID),
	)

	search := r.URL.Query().Get("search")
	films, err := h.service.SearchCurationFilms(ctx, search)
	if err != nil {
		log.ErrorContext(ctx, "searching curation films", slog.String("error", err.Error()))
		http.Error(w, "Could not search films", http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	results := CurationResultsView{Search: search, Films: films}
	if err = view.FreezeFrameCuration.For(ctx).ExecuteTemplate(&buf, "ffCurationResults", results); err != nil {
		log.ErrorContext(ctx, "rendering search results", slog.String("error", err.Error()))
		http.Error(w, "Could not display results", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

func (h *Handler) FilmCurationPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "FilmCurationPage"),
		slog.String("request_id", reqID),
	)

	filmID, err := parseFilmID(r)
	if err != nil {
		log.WarnContext(ctx, "invalid film id", slog.String("error", err.Error()))
		http.Error(w, "Invalid film", http.StatusBadRequest)
		return
	}

	c, err := h.service.GetFilmCuration(ctx, filmID)
	if err != nil {
		if errors.Is(err, ErrUnknownFilm) {
			log.WarnContext(ctx, "unknown film", slog.String("error", err.Error()))
			http.Redirect(w, r, notInCatalogueURL, http.StatusSeeOther)
			return
		}
		log.ErrorContext(ctx, "loading film curation", slog.String("error", err.Error()))
		http.Error(w, "Could not load this film", http.StatusInternalServerError)
		return
	}

	v := FilmCurationView{
		ID:          filmID,
		Title:       c.Film.Title,
		Year:        c.Film.Year,
		Frames:      c.Frames,
		Schedulable: c.Schedulable,
		Message:     r.URL.Query().Get("message"),
		Error:       r.URL.Query().Get("error"),
	}
	for i, covered := range c.Covered {
		rank := i + 1
		label := strconv.Itoa(rank)
		switch rank {
		case 1:
			label = "1 · Hardest"
		case FramesPerReel:
			label = strconv.Itoa(rank) + " · Easiest"
		}
		v.Ranks = append(v.Ranks, RankCoverage{Rank: rank, Label: label, Covered: covered})
		if !covered {
			v.Missing = append(v.Missing, rank)
		}
	}
	var buf bytes.Buffer
	if err = view.FreezeFrameFilm.For(ctx).ExecuteTemplate(&buf, "base", v); err != nil {
		log.ErrorContext(ctx, "rendering film curation", slog.String("error", err.Error()))
		http.Error(w, "Could not display this film", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

func (h *Handler) ImportBackdrops(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "ImportBackdrops"),
		slog.String("request_id", reqID),
	)

	filmID, err := parseFilmID(r)
	if err != nil {
		log.WarnContext(ctx, "invalid film id", slog.String("error", err.Error()))
		http.Error(w, "Invalid film", http.StatusBadRequest)
		return
	}
	filmPage := fmt.Sprintf("/admin/freezeframe/films/%d", filmID)

	if err = h.service.ImportBackdrops(ctx, filmID); err != nil {
		switch {
		case errors.Is(err, ErrInvalidFilmID), errors.Is(err, ErrUnknownFilm):
			log.WarnContext(ctx, "film not in catalogue", slog.String("error", err.Error()))
			http.Redirect(w, r, notInCatalogueURL, http.StatusSeeOther)
		case errors.Is(err, ErrTMDBUnavailable):
			log.ErrorContext(ctx, "fetching backdrops from tmdb", slog.String("error", err.Error()))
			retry := url.Values{"error": {"TMDB could not provide stills. Please try again."}}
			http.Redirect(w, r, filmPage+"?"+retry.Encode(), http.StatusSeeOther)
		default:
			log.ErrorContext(ctx, "importing frames", slog.String("error", err.Error()))
			http.Error(w, "Could not import stills", http.StatusInternalServerError)
		}
		return
	}
	imported := url.Values{"message": {"Stills imported from TMDB."}}
	http.Redirect(w, r, filmPage+"?"+imported.Encode(), http.StatusSeeOther)
}

type SaveCurationRequest struct {
	FilmID   int32
	Reviewed bool
	Orders   map[int32]int16
}

func GetSaveCurationRequest(r *http.Request) (SaveCurationRequest, error) {
	filmID, err := parseFilmID(r)
	if err != nil {
		return SaveCurationRequest{}, err
	}
	if err = r.ParseForm(); err != nil {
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
		FilmID:   filmID,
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
	filmPage := fmt.Sprintf("/admin/freezeframe/films/%d", body.FilmID)

	if err = h.service.SaveCuration(ctx, body.FilmID, body.Reviewed, body.Orders); err != nil {
		var message string
		switch {
		case errors.Is(err, ErrFramesNotReviewed):
			message = "Confirm that the stills show no titles, credits or answer-revealing text before saving."
		case errors.Is(err, ErrInvalidDifficulty):
			message = fmt.Sprintf("Difficulties go from 1 to %d.", FramesPerReel)
		case errors.Is(err, ErrFrameNotInFilm):
			message = "One of the stills does not belong to this film. Reload the page and try again."
		case errors.Is(err, ErrUnknownFilm):
			log.WarnContext(ctx, "unknown film", slog.String("error", err.Error()))
			http.Redirect(w, r, notInCatalogueURL, http.StatusSeeOther)
			return
		default:
			log.ErrorContext(ctx, "saving curation", slog.String("error", err.Error()))
			http.Error(w, "Could not save curation", http.StatusInternalServerError)
			return
		}
		log.WarnContext(ctx, "curation rejected", slog.String("error", err.Error()))
		http.Redirect(w, r, filmPage+"?"+url.Values{"error": {message}}.Encode(), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, filmPage+"?"+url.Values{"message": {"Curation saved."}}.Encode(), http.StatusSeeOther)
}

func (h *Handler) SchedulePage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reqID := middleware.GetRequestID(ctx)
	log := h.logger.With(
		slog.String("method", "SchedulePage"),
		slog.String("request_id", reqID),
	)

	query := r.URL.Query()
	v := ScheduleView{Message: query.Get("message"), Error: query.Get("error")}
	selected := query.Get("date")
	if selected != "" {
		if _, err := time.Parse(time.DateOnly, selected); err != nil {
			log.WarnContext(ctx, "invalid schedule date", slog.String("error", err.Error()))
			selected = ""
			v.Error = "That date is not valid. Pick a day from the list."
		}
	}

	schedule, err := h.service.GetSchedule(ctx)
	if err != nil {
		log.ErrorContext(ctx, "loading schedule", slog.String("error", err.Error()))
		http.Error(w, "Could not load the schedule", http.StatusInternalServerError)
		return
	}

	for i, day := range schedule.Days {
		date := day.Date.Format(time.DateOnly)
		v.Days = append(v.Days, ScheduleDayView{
			Date:      date,
			Label:     day.Date.Format("Mon 2 Jan"),
			Today:     i == 0,
			Selected:  date == selected,
			Scheduled: day.Scheduled,
			Titles:    day.Titles,
		})
	}
	for i := range v.Days {
		if v.Days[i].Selected {
			v.Selected = &v.Days[i]
		}
	}
	if selected != "" && v.Selected == nil && v.Error == "" {
		v.Error = fmt.Sprintf("Games can only be planned for the next %d days.", ScheduleHorizonDays)
	}
	v.ReadyFilms = schedule.ReadyFilms
	for reel := 1; reel <= ReelsPerGame; reel++ {
		v.Reels = append(v.Reels, reel)
	}

	var buf bytes.Buffer
	if err = view.FreezeFrameSchedule.For(ctx).ExecuteTemplate(&buf, "base", v); err != nil {
		log.ErrorContext(ctx, "rendering schedule page", slog.String("error", err.Error()))
		http.Error(w, "Could not display the schedule", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}

type ScheduleGameRequest struct {
	Date    time.Time
	FilmIDs []int32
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
	return ScheduleGameRequest{Date: date, FilmIDs: filmIDs}, nil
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
		retry := url.Values{"error": {fmt.Sprintf("Choose a day and %d films.", ReelsPerGame)}}
		http.Redirect(w, r, "/admin/freezeframe/schedule?"+retry.Encode(), http.StatusSeeOther)
		return
	}
	dayPage := url.Values{"date": {body.Date.Format(time.DateOnly)}}

	if _, err = h.service.ScheduleGame(ctx, body.Date, body.FilmIDs); err != nil {
		var invalid *ValidationError
		var message string
		switch {
		case errors.Is(err, ErrPastDate):
			message = "That day has already passed."
		case errors.Is(err, ErrInvalidFilmID), errors.Is(err, ErrRepeatedFilm):
			message = fmt.Sprintf("Choose %d different films.", ReelsPerGame)
		case errors.Is(err, ErrUnknownFilm):
			message = "One of the films is not in the catalogue."
		case errors.As(err, &invalid):
			message = "One of the films is not fully curated: " + err.Error()
		case errors.Is(err, database.ErrDuplicateEntry):
			message = "That day already has a game."
		default:
			log.ErrorContext(ctx, "scheduling game", slog.String("error", err.Error()))
			http.Error(w, "Could not schedule", http.StatusInternalServerError)
			return
		}
		log.WarnContext(ctx, "schedule rejected", slog.String("error", err.Error()))
		dayPage.Set("error", message)
		http.Redirect(w, r, "/admin/freezeframe/schedule?"+dayPage.Encode(), http.StatusSeeOther)
		return
	}
	done := url.Values{"message": {"Game scheduled for " + body.Date.Format("Mon 2 Jan") + "."}}
	http.Redirect(w, r, "/admin/freezeframe/schedule?"+done.Encode(), http.StatusSeeOther)
}
