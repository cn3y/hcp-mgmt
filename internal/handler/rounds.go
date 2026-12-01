package handler

import (
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/cn3y/hcp-mgmt/internal/repository"
	"github.com/cn3y/hcp-mgmt/internal/service"
	"github.com/cn3y/hcp-mgmt/internal/templates/pages"
)

type RoundsHandler struct {
	roundSvc     *service.RoundService
	playerRepo   *repository.PlayerRepository
	courseRepo   *repository.CourseRepository
	handicapRepo *repository.HandicapRepository
}

func NewRoundsHandler(rs *service.RoundService, pr *repository.PlayerRepository, cr *repository.CourseRepository, hr *repository.HandicapRepository) *RoundsHandler {
	return &RoundsHandler{roundSvc: rs, playerRepo: pr, courseRepo: cr, handicapRepo: hr}
}

func (h *RoundsHandler) List(w http.ResponseWriter, r *http.Request) {
	playerID := int64(1)
	if p := r.URL.Query().Get("player_id"); p != "" {
		playerID, _ = strconv.ParseInt(p, 10, 64)
	}
	players, _ := h.playerRepo.GetAll(r.Context())
	rounds, _ := h.roundSvc.RoundRepo().GetAll(r.Context(), playerID)
	pages.RoundList(rounds, players, playerID).Render(r.Context(), w)
}

func (h *RoundsHandler) New(w http.ResponseWriter, r *http.Request) {
	players, _ := h.playerRepo.GetAll(r.Context())
	courses, _ := h.courseRepo.GetAll(r.Context())
	pages.RoundForm(players, courses, nil, "").Render(r.Context(), w)
}

// Tees returns the tee dropdown fragment for the selected course (HTMX, GET /api/tees?course_id=…).
// An empty or unknown course clears the dropdown.
func (h *RoundsHandler) Tees(w http.ResponseWriter, r *http.Request) {
	courseID, err := strconv.ParseInt(r.URL.Query().Get("course_id"), 10, 64)
	if err != nil || courseID <= 0 {
		w.WriteHeader(http.StatusOK)
		return
	}
	if _, err := h.courseRepo.GetByID(r.Context(), courseID); err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	tees, err := h.courseRepo.GetTeesByCourse(r.Context(), courseID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	pages.TeeSelect(courseID, tees).Render(r.Context(), w)
}

func (h *RoundsHandler) Create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültige Anfrage", http.StatusBadRequest)
		return
	}

	renderErr := func(msg string) {
		players, _ := h.playerRepo.GetAll(r.Context())
		courses, _ := h.courseRepo.GetAll(r.Context())
		w.WriteHeader(http.StatusUnprocessableEntity)
		pages.RoundForm(players, courses, nil, msg).Render(r.Context(), w)
	}

	form, msg := parseRoundForm(r)
	if msg != "" {
		renderErr(msg)
		return
	}
	date, msg := parseRoundDate(r.FormValue("date"))
	if msg != "" {
		renderErr(msg)
		return
	}
	roundType, msg := parseRoundType(r.FormValue("type"))
	if msg != "" {
		renderErr(msg)
		return
	}
	if _, err := h.playerRepo.GetByID(r.Context(), form.PlayerID); err != nil {
		renderErr("Spieler nicht gefunden.")
		return
	}

	currentHI := 54.0
	if hi, err := h.handicapRepo.GetCurrentHI(r.Context(), form.PlayerID); err == nil && hi != nil {
		currentHI = hi.HandicapIndex
	}

	result, err := h.roundSvc.Create(r.Context(), service.CreateRoundInput{
		PlayerID:    form.PlayerID,
		TeeID:       form.TeeID,
		Date:        date,
		Type:        roundType,
		HolesPlayed: form.HolesPlayed,
		FirstHole:   form.FirstHole,
		GrossScores: form.GrossScores,
	}, currentHI)
	if err != nil {
		var inputErr *service.InputError
		if errors.As(err, &inputErr) {
			renderErr(inputErr.Msg)
			return
		}
		slog.Error("create round failed", "err", err)
		renderErr("Die Runde konnte nicht gespeichert werden.")
		return
	}

	http.Redirect(w, r, "/rounds/"+strconv.FormatInt(result.Round.ID, 10), http.StatusSeeOther)
}

func (h *RoundsHandler) Detail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	round, err := h.roundSvc.RoundRepo().GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	scores, _ := h.roundSvc.RoundRepo().GetHoleScores(r.Context(), id)
	pages.RoundDetail(round, scores).Render(r.Context(), w)
}

func (h *RoundsHandler) Simulate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültige Anfrage", http.StatusBadRequest)
		return
	}

	form, msg := parseRoundForm(r)
	if msg != "" {
		http.Error(w, msg, http.StatusUnprocessableEntity)
		return
	}

	currentHI := 54.0
	if hi, err := h.handicapRepo.GetCurrentHI(r.Context(), form.PlayerID); err == nil && hi != nil {
		currentHI = hi.HandicapIndex
	}

	tee, err := h.courseRepo.GetTeeByID(r.Context(), form.TeeID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Abschlag nicht gefunden.", http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	holes, err := h.courseRepo.GetHolesByTee(r.Context(), form.TeeID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	played := service.PlayedHoles(holes, form.FirstHole, form.HolesPlayed)
	if played == nil {
		http.Error(w, "Für diesen Abschlag sind nicht alle Löcher erfasst.", http.StatusUnprocessableEntity)
		return
	}

	courseHC := service.CourseHandicap(currentHI, tee.SlopeRating, tee.CourseRating, tee.Par)
	totalAGS := 0
	for i := 0; i < form.HolesPlayed; i++ {
		totalAGS += service.AdjustedGrossScore(form.GrossScores[i], played[i].Par, played[i].StrokeIndex, courseHC)
	}

	cr := tee.CourseRating
	if form.HolesPlayed == 9 {
		cr = cr / 2
	}
	sd := service.ScoreDifferential(totalAGS, cr, tee.SlopeRating, 0)
	if form.HolesPlayed == 9 {
		sd = math.Round((sd+service.NineHoleSupplement(currentHI))*10) / 10
	}

	simHI, ok, err := h.roundSvc.HcpSvc().Simulate(r.Context(), form.PlayerID, sd, currentHI)
	if err != nil {
		serverError(w, r, err)
		return
	}

	pages.SimulateResult(sd, simHI, ok, currentHI).Render(r.Context(), w)
}

func (h *RoundsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	round, err := h.roundSvc.Delete(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/rounds?player_id="+strconv.FormatInt(round.PlayerID, 10), http.StatusSeeOther)
}
