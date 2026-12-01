package handler

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/cn3y/hcp-mgmt/internal/model"
	"github.com/cn3y/hcp-mgmt/internal/repository"
	"github.com/cn3y/hcp-mgmt/internal/templates/pages"
)

type CoursesHandler struct {
	courseRepo *repository.CourseRepository
}

func NewCoursesHandler(cr *repository.CourseRepository) *CoursesHandler {
	return &CoursesHandler{courseRepo: cr}
}

func (h *CoursesHandler) List(w http.ResponseWriter, r *http.Request) {
	courses, err := h.courseRepo.GetAll(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	pages.CourseList(courses).Render(r.Context(), w)
}

func (h *CoursesHandler) New(w http.ResponseWriter, r *http.Request) {
	pages.CourseForm(model.Course{}, "").Render(r.Context(), w)
}

func (h *CoursesHandler) Create(w http.ResponseWriter, r *http.Request) {
	location := strings.TrimSpace(r.FormValue("location"))
	name, msg := cleanName(r.FormValue("name"))
	if msg == "" && utf8.RuneCountInString(location) > maxNameLen {
		msg = fmt.Sprintf("Ort darf höchstens %d Zeichen lang sein.", maxNameLen)
	}
	if msg != "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		pages.CourseForm(model.Course{Name: name, Location: location}, msg).Render(r.Context(), w)
		return
	}
	course, err := h.courseRepo.Create(r.Context(), name, location)
	if err != nil {
		slog.Error("create course failed", "err", err)
		w.WriteHeader(http.StatusInternalServerError)
		pages.CourseForm(model.Course{Name: name, Location: location}, "Der Platz konnte nicht gespeichert werden.").Render(r.Context(), w)
		return
	}
	http.Redirect(w, r, "/courses/"+strconv.FormatInt(course.ID, 10), http.StatusSeeOther)
}

func (h *CoursesHandler) Detail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	course, err := h.courseRepo.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	tees, err := h.courseRepo.GetTeesByCourse(r.Context(), id)
	if err != nil {
		serverError(w, r, err)
		return
	}
	holesByTee := map[int64][]model.Hole{}
	for _, t := range tees {
		holes, err := h.courseRepo.GetHolesByTee(r.Context(), t.ID)
		if err != nil {
			serverError(w, r, err)
			return
		}
		holesByTee[t.ID] = holes
	}
	roundCount, err := h.courseRepo.CountRounds(r.Context(), id)
	if err != nil {
		serverError(w, r, err)
		return
	}
	pages.CourseDetail(course, tees, holesByTee, roundCount).Render(r.Context(), w)
}

// Delete removes a course with its tees and holes. Courses with rounds are
// kept, because those rounds count towards the players' handicaps.
func (h *CoursesHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := h.courseRepo.GetByID(r.Context(), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
		} else {
			serverError(w, r, err)
		}
		return
	}
	n, err := h.courseRepo.CountRounds(r.Context(), id)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if n > 0 {
		http.Error(w, "Der Platz kann nicht gelöscht werden, solange Runden darauf erfasst sind.", http.StatusConflict)
		return
	}
	if err := h.courseRepo.Delete(r.Context(), id); err != nil {
		serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/courses", http.StatusSeeOther)
}

// teeOfCourse loads the tee from the URL and makes sure it belongs to the
// course in the URL. It writes a 404/500 response and returns nil otherwise.
func (h *CoursesHandler) teeOfCourse(w http.ResponseWriter, r *http.Request) (int64, *model.Tee) {
	courseID, err1 := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	teeID, err2 := strconv.ParseInt(chi.URLParam(r, "teeID"), 10, 64)
	if err1 != nil || err2 != nil {
		http.NotFound(w, r)
		return 0, nil
	}
	tee, err := h.courseRepo.GetTeeByID(r.Context(), teeID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && tee.CourseID != courseID) {
		http.NotFound(w, r)
		return 0, nil
	}
	if err != nil {
		serverError(w, r, err)
		return 0, nil
	}
	return courseID, tee
}

func (h *CoursesHandler) HolesForm(w http.ResponseWriter, r *http.Request) {
	courseID, tee := h.teeOfCourse(w, r)
	if tee == nil {
		return
	}
	existing, err := h.courseRepo.GetHolesByTee(r.Context(), tee.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	pages.HolesForm(courseID, tee, existing).Render(r.Context(), w)
}

func (h *CoursesHandler) CreateTee(w http.ResponseWriter, r *http.Request) {
	courseID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := h.courseRepo.GetByID(r.Context(), courseID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
		} else {
			serverError(w, r, err)
		}
		return
	}

	tee, msg := parseTee(r, courseID)
	if msg != "" {
		http.Error(w, msg, http.StatusUnprocessableEntity)
		return
	}

	created, err := h.courseRepo.CreateTee(r.Context(), tee)
	if err != nil {
		serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/courses/"+strconv.FormatInt(courseID, 10)+"/tees/"+strconv.FormatInt(created.ID, 10)+"/holes", http.StatusSeeOther)
}

func (h *CoursesHandler) CreateHoles(w http.ResponseWriter, r *http.Request) {
	courseID, tee := h.teeOfCourse(w, r)
	if tee == nil {
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Ungültige Anfrage", http.StatusBadRequest)
		return
	}

	holes := make([]model.Hole, 0, 18)
	for i := 1; i <= 18; i++ {
		parStr, siStr := r.FormValue("par_"+strconv.Itoa(i)), r.FormValue("si_"+strconv.Itoa(i))
		if parStr == "" && siStr == "" {
			continue // hole left empty (e.g. 9-hole course)
		}
		parVal, errP := strconv.Atoi(parStr)
		siVal, errSI := strconv.Atoi(siStr)
		if errP != nil || parVal < 3 || parVal > 5 {
			http.Error(w, fmt.Sprintf("Loch %d: Par muss 3, 4 oder 5 sein.", i), http.StatusUnprocessableEntity)
			return
		}
		if errSI != nil || siVal < 1 || siVal > 18 {
			http.Error(w, fmt.Sprintf("Loch %d: SI muss zwischen 1 und 18 liegen.", i), http.StatusUnprocessableEntity)
			return
		}
		holes = append(holes, model.Hole{
			TeeID:       tee.ID,
			Number:      i,
			Par:         parVal,
			StrokeIndex: siVal,
		})
	}

	if err := h.courseRepo.UpsertHoles(r.Context(), holes); err != nil {
		serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/courses/"+strconv.FormatInt(courseID, 10), http.StatusSeeOther)
}
