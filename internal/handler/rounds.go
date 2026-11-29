package handler

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/cn3y/hcp-mgmt/internal/model"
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
		http.Error(w, "Abschläge konnten nicht geladen werden", http.StatusInternalServerError)
		return
	}
	pages.TeeSelect(courseID, tees).Render(r.Context(), w)
}

func (h *RoundsHandler) Create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	playerID, _ := strconv.ParseInt(r.FormValue("player_id"), 10, 64)
	teeID, _ := strconv.ParseInt(r.FormValue("tee_id"), 10, 64)
	holesPlayed, _ := strconv.Atoi(r.FormValue("holes_played"))
	dateStr := r.FormValue("date")
	roundType := model.RoundType(r.FormValue("type"))

	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		date = time.Now()
	}

	grossScores := make([]int, holesPlayed)
	for i := 1; i <= holesPlayed; i++ {
		grossScores[i-1], _ = strconv.Atoi(r.FormValue("hole_" + strconv.Itoa(i)))
	}

	currentHI := 54.0
	if hi, err := h.handicapRepo.GetCurrentHI(r.Context(), playerID); err == nil && hi != nil {
		currentHI = hi.HandicapIndex
	}

	result, err := h.roundSvc.Create(r.Context(), service.CreateRoundInput{
		PlayerID:    playerID,
		TeeID:       teeID,
		Date:        date,
		Type:        roundType,
		HolesPlayed: holesPlayed,
		GrossScores: grossScores,
	}, currentHI)

	if err != nil {
		players, _ := h.playerRepo.GetAll(r.Context())
		courses, _ := h.courseRepo.GetAll(r.Context())
		pages.RoundForm(players, courses, nil, err.Error()).Render(r.Context(), w)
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
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	playerID, _ := strconv.ParseInt(r.FormValue("player_id"), 10, 64)
	teeID, _ := strconv.ParseInt(r.FormValue("tee_id"), 10, 64)
	holesPlayed, _ := strconv.Atoi(r.FormValue("holes_played"))

	grossScores := make([]int, holesPlayed)
	for i := 1; i <= holesPlayed; i++ {
		grossScores[i-1], _ = strconv.Atoi(r.FormValue("hole_" + strconv.Itoa(i)))
	}

	currentHI := 54.0
	if hi, err := h.handicapRepo.GetCurrentHI(r.Context(), playerID); err == nil && hi != nil {
		currentHI = hi.HandicapIndex
	}

	tee, err := h.courseRepo.GetTeeByID(r.Context(), teeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	holes, err := h.courseRepo.GetHolesByTee(r.Context(), teeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	courseHC := service.CourseHandicap(currentHI, tee.SlopeRating, tee.CourseRating, tee.Par)
	totalAGS := 0
	for i := 0; i < holesPlayed && i < len(holes); i++ {
		adj := service.AdjustedGrossScore(grossScores[i], holes[i].Par, holes[i].StrokeIndex, courseHC)
		totalAGS += adj
	}

	cr := tee.CourseRating
	if holesPlayed == 9 {
		cr = cr / 2
	}
	sd := service.ScoreDifferential(totalAGS, cr, tee.SlopeRating, 0)
	if holesPlayed == 9 {
		sd = math.Round((sd+service.NineHoleSupplement(currentHI))*10) / 10
	}

	simHI, ok, err := h.roundSvc.HcpSvc().Simulate(r.Context(), playerID, sd, currentHI)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	pages.SimulateResult(sd, simHI, ok, currentHI).Render(r.Context(), w)
}
