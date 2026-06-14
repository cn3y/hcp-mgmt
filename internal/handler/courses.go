package handler

import (
	"net/http"
	"strconv"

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
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	pages.CourseList(courses).Render(r.Context(), w)
}

func (h *CoursesHandler) New(w http.ResponseWriter, r *http.Request) {
	pages.CourseForm(model.Course{}, "").Render(r.Context(), w)
}

func (h *CoursesHandler) Create(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("name")
	location := r.FormValue("location")
	if name == "" {
		pages.CourseForm(model.Course{Location: location}, "Name darf nicht leer sein.").Render(r.Context(), w)
		return
	}
	course, err := h.courseRepo.Create(r.Context(), name, location)
	if err != nil {
		pages.CourseForm(model.Course{Name: name, Location: location}, err.Error()).Render(r.Context(), w)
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
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	holesByTee := map[int64][]model.Hole{}
	for _, t := range tees {
		holes, err := h.courseRepo.GetHolesByTee(r.Context(), t.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		holesByTee[t.ID] = holes
	}
	pages.CourseDetail(course, tees, holesByTee).Render(r.Context(), w)
}

func (h *CoursesHandler) HolesForm(w http.ResponseWriter, r *http.Request) {
	courseID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	teeID, err := strconv.ParseInt(chi.URLParam(r, "teeID"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	tee, err := h.courseRepo.GetTeeByID(r.Context(), teeID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	existing, _ := h.courseRepo.GetHolesByTee(r.Context(), teeID)
	pages.HolesForm(courseID, tee, existing).Render(r.Context(), w)
}

func (h *CoursesHandler) CreateTee(w http.ResponseWriter, r *http.Request) {
	courseID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	cr, _ := strconv.ParseFloat(r.FormValue("course_rating"), 64)
	slope, _ := strconv.Atoi(r.FormValue("slope_rating"))
	par, _ := strconv.Atoi(r.FormValue("par"))

	tee := model.Tee{
		CourseID:     courseID,
		Name:         r.FormValue("name"),
		Gender:       r.FormValue("gender"),
		CourseRating: cr,
		SlopeRating:  slope,
		Par:          par,
	}

	created, err := h.courseRepo.CreateTee(r.Context(), tee)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/courses/"+strconv.FormatInt(courseID, 10)+"/tees/"+strconv.FormatInt(created.ID, 10)+"/holes", http.StatusSeeOther)
}

func (h *CoursesHandler) CreateHoles(w http.ResponseWriter, r *http.Request) {
	courseID, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	teeID, err := strconv.ParseInt(chi.URLParam(r, "teeID"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	holes := make([]model.Hole, 0, 18)
	for i := 1; i <= 18; i++ {
		parVal, errP := strconv.Atoi(r.FormValue("par_" + strconv.Itoa(i)))
		siVal, errSI := strconv.Atoi(r.FormValue("si_" + strconv.Itoa(i)))
		if errP != nil || errSI != nil {
			continue
		}
		holes = append(holes, model.Hole{
			TeeID:       teeID,
			Number:      i,
			Par:         parVal,
			StrokeIndex: siVal,
		})
	}

	if err := h.courseRepo.UpsertHoles(r.Context(), holes); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/courses/"+strconv.FormatInt(courseID, 10), http.StatusSeeOther)
}
