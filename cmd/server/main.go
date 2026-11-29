package main

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/cn3y/hcp-mgmt/internal/db"
	"github.com/cn3y/hcp-mgmt/internal/handler"
	"github.com/cn3y/hcp-mgmt/internal/repository"
	"github.com/cn3y/hcp-mgmt/internal/service"
)

func main() {
	database, err := db.Open()
	if err != nil {
		slog.Error("failed to open database", "err", err)
		os.Exit(1)
	}
	defer database.Close()

	// Repositories
	playerRepo := repository.NewPlayerRepository(database)
	courseRepo := repository.NewCourseRepository(database)
	roundRepo := repository.NewRoundRepository(database)
	handicapRepo := repository.NewHandicapRepository(database)

	// Services
	handicapSvc := service.NewHandicapService(handicapRepo)
	roundSvc := service.NewRoundService(roundRepo, courseRepo, handicapSvc)

	// Handlers
	dashboardHandler := handler.NewHandicapHandler(handicapSvc, playerRepo, handicapRepo, roundRepo)
	playerHandler := handler.NewPlayersHandler(playerRepo, handicapRepo)
	courseHandler := handler.NewCoursesHandler(courseRepo)
	roundHandler := handler.NewRoundsHandler(roundSvc, playerRepo, courseRepo, handicapRepo)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	r.Get("/", dashboardHandler.Dashboard)

	r.Route("/players", func(r chi.Router) {
		r.Get("/", playerHandler.List)
		r.Get("/new", playerHandler.New)
		r.Post("/", playerHandler.Create)
		r.Get("/{id}", playerHandler.Detail)
	})

	r.Route("/courses", func(r chi.Router) {
		r.Get("/", courseHandler.List)
		r.Get("/new", courseHandler.New)
		r.Post("/", courseHandler.Create)
		r.Get("/{id}", courseHandler.Detail)
		r.Post("/{id}/tees", courseHandler.CreateTee)
		r.Get("/{id}/tees/{teeID}/holes", courseHandler.HolesForm)
		r.Post("/{id}/tees/{teeID}/holes", courseHandler.CreateHoles)
	})

	r.Route("/rounds", func(r chi.Router) {
		r.Get("/", roundHandler.List)
		r.Get("/new", roundHandler.New)
		r.Post("/", roundHandler.Create)
		r.Post("/simulate", roundHandler.Simulate)
		r.Get("/{id}", roundHandler.Detail)
	})

	r.Get("/api/tees", roundHandler.Tees)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	slog.Info("starting server", "port", port)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
}
