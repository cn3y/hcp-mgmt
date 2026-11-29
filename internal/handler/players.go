package handler

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/cn3y/hcp-mgmt/internal/model"
	"github.com/cn3y/hcp-mgmt/internal/repository"
	"github.com/cn3y/hcp-mgmt/internal/templates/pages"
)

type PlayersHandler struct {
	playerRepo   *repository.PlayerRepository
	handicapRepo *repository.HandicapRepository
}

func NewPlayersHandler(pr *repository.PlayerRepository, hr *repository.HandicapRepository) *PlayersHandler {
	return &PlayersHandler{playerRepo: pr, handicapRepo: hr}
}

func (h *PlayersHandler) List(w http.ResponseWriter, r *http.Request) {
	players, err := h.playerRepo.GetAll(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	pages.PlayerList(players).Render(r.Context(), w)
}

func (h *PlayersHandler) New(w http.ResponseWriter, r *http.Request) {
	pages.PlayerForm(model.Player{}, "").Render(r.Context(), w)
}

func (h *PlayersHandler) Create(w http.ResponseWriter, r *http.Request) {
	name, msg := cleanName(r.FormValue("name"))
	if msg != "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		pages.PlayerForm(model.Player{}, msg).Render(r.Context(), w)
		return
	}
	if _, err := h.playerRepo.Create(r.Context(), name); err != nil {
		slog.Error("create player failed", "err", err)
		w.WriteHeader(http.StatusInternalServerError)
		pages.PlayerForm(model.Player{Name: name}, "Der Spieler konnte nicht gespeichert werden.").Render(r.Context(), w)
		return
	}
	http.Redirect(w, r, "/players", http.StatusSeeOther)
}

func (h *PlayersHandler) Detail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	player, err := h.playerRepo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	history, err := h.handicapRepo.GetHistory(r.Context(), id)
	if err != nil {
		serverError(w, r, err)
		return
	}
	pages.PlayerDetail(player, history).Render(r.Context(), w)
}
