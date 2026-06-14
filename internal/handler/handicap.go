package handler

import (
	"net/http"

	"github.com/cn3y/hcp-mgmt/internal/repository"
	"github.com/cn3y/hcp-mgmt/internal/service"
	"github.com/cn3y/hcp-mgmt/internal/templates/pages"
)

type HandicapHandler struct {
	hcpSvc      *service.HandicapService
	playerRepo  *repository.PlayerRepository
	handicapRepo *repository.HandicapRepository
	roundRepo   *repository.RoundRepository
}

func NewHandicapHandler(hs *service.HandicapService, pr *repository.PlayerRepository, hr *repository.HandicapRepository, rr *repository.RoundRepository) *HandicapHandler {
	return &HandicapHandler{hcpSvc: hs, playerRepo: pr, handicapRepo: hr, roundRepo: rr}
}

func (h *HandicapHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	players, err := h.playerRepo.GetAll(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// For single-user setup, use the first player
	if len(players) == 0 {
		pages.Dashboard(nil, nil, nil).Render(r.Context(), w)
		return
	}

	player := &players[0]
	hi, _ := h.handicapRepo.GetCurrentHI(r.Context(), player.ID)
	recent, _ := h.roundRepo.GetRecent(r.Context(), player.ID, 10)

	pages.Dashboard(player, hi, recent).Render(r.Context(), w)
}
