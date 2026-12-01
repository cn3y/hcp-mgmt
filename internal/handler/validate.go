package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cn3y/hcp-mgmt/internal/model"
)

const (
	maxNameLen   = 100
	minHoleGross = 1
	maxHoleGross = 15 // matches the max attribute of the score inputs
)

// roundForm holds the validated fields shared by round creation and simulation.
type roundForm struct {
	PlayerID    int64
	TeeID       int64
	HolesPlayed int
	FirstHole   int // 1, or 10 for a back-nine round
	GrossScores []int
}

// parseRoundForm validates player, tee, number of holes and per-hole scores.
// The returned message is meant for the user; it is empty on success.
func parseRoundForm(r *http.Request) (roundForm, string) {
	var f roundForm
	var err error

	if f.PlayerID, err = strconv.ParseInt(r.FormValue("player_id"), 10, 64); err != nil || f.PlayerID <= 0 {
		return f, "Bitte einen Spieler wählen."
	}
	if f.TeeID, err = strconv.ParseInt(r.FormValue("tee_id"), 10, 64); err != nil || f.TeeID <= 0 {
		return f, "Bitte einen Abschlag wählen."
	}
	// Must be validated before it is used as a slice length.
	f.HolesPlayed, err = strconv.Atoi(r.FormValue("holes_played"))
	if err != nil || (f.HolesPlayed != 9 && f.HolesPlayed != 18) {
		return f, "Es können nur 9 oder 18 Löcher eingetragen werden."
	}
	f.FirstHole = 1
	if f.HolesPlayed == 9 {
		switch r.FormValue("nine") {
		case "", "front":
		case "back":
			f.FirstHole = 10
		default:
			return f, "Bitte Front 9 oder Back 9 wählen."
		}
	}

	f.GrossScores = make([]int, f.HolesPlayed)
	for i := 1; i <= f.HolesPlayed; i++ {
		v, err := strconv.Atoi(r.FormValue("hole_" + strconv.Itoa(i)))
		if err != nil || v < minHoleGross || v > maxHoleGross {
			return f, fmt.Sprintf("Loch %d: Score muss zwischen %d und %d liegen.", f.FirstHole+i-1, minHoleGross, maxHoleGross)
		}
		f.GrossScores[i-1] = v
	}
	return f, ""
}

// parseRoundDate accepts a YYYY-MM-DD date that is not in the future.
func parseRoundDate(s string) (time.Time, string) {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, "Bitte ein gültiges Datum angeben."
	}
	if d.After(time.Now()) {
		return time.Time{}, "Das Datum darf nicht in der Zukunft liegen."
	}
	return d, ""
}

func parseRoundType(s string) (model.RoundType, string) {
	switch t := model.RoundType(s); t {
	case model.RoundTypeHCP, model.RoundTypeTraining:
		return t, ""
	default:
		return "", "Ungültiger Rundentyp."
	}
}

// cleanName trims a user-supplied name and enforces a sane length.
func cleanName(s string) (string, string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "Name darf nicht leer sein."
	}
	if utf8.RuneCountInString(s) > maxNameLen {
		return "", fmt.Sprintf("Name darf höchstens %d Zeichen lang sein.", maxNameLen)
	}
	return s, ""
}

// parseTee validates the tee form. Ranges follow WHS limits
// (Slope 55–155) with generous bounds for Course Rating and Par.
func parseTee(r *http.Request, courseID int64) (model.Tee, string) {
	name, msg := cleanName(r.FormValue("name"))
	if msg != "" {
		return model.Tee{}, msg
	}
	gender := r.FormValue("gender")
	if gender != "M" && gender != "F" {
		return model.Tee{}, "Ungültiges Geschlecht."
	}
	cr, err := strconv.ParseFloat(r.FormValue("course_rating"), 64)
	if err != nil || !(cr >= 20 && cr <= 90) { // negated form also rejects NaN
		return model.Tee{}, "Course Rating muss zwischen 20 und 90 liegen."
	}
	slope, err := strconv.Atoi(r.FormValue("slope_rating"))
	if err != nil || slope < 55 || slope > 155 {
		return model.Tee{}, "Slope Rating muss zwischen 55 und 155 liegen."
	}
	par, err := strconv.Atoi(r.FormValue("par"))
	if err != nil || par < 27 || par > 90 {
		return model.Tee{}, "Par muss zwischen 27 und 90 liegen."
	}
	return model.Tee{
		CourseID:     courseID,
		Name:         name,
		Gender:       gender,
		CourseRating: cr,
		SlopeRating:  slope,
		Par:          par,
	}, ""
}
