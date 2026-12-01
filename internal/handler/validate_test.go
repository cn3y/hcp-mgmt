package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func newForm(v url.Values) *http.Request {
	r := httptest.NewRequest("POST", "/", strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func validRound(holes int) url.Values {
	v := url.Values{"player_id": {"1"}, "tee_id": {"1"}, "holes_played": {strconv.Itoa(holes)}}
	for i := 1; i <= holes; i++ {
		v.Set("hole_"+strconv.Itoa(i), "5")
	}
	return v
}

func TestParseRoundForm(t *testing.T) {
	for _, holes := range []int{9, 18} {
		f, msg := parseRoundForm(newForm(validRound(holes)))
		if msg != "" || len(f.GrossScores) != holes {
			t.Errorf("%d holes: msg=%q scores=%d", holes, msg, len(f.GrossScores))
		}
	}

	for nine, first := range map[string]int{"": 1, "front": 1, "back": 10} {
		v := validRound(9)
		v.Set("nine", nine)
		if f, msg := parseRoundForm(newForm(v)); msg != "" || f.FirstHole != first {
			t.Errorf("nine=%q: msg=%q first=%d, want %d", nine, msg, f.FirstHole, first)
		}
	}
	if f, _ := parseRoundForm(newForm(validRound(18))); f.FirstHole != 1 {
		t.Errorf("18 holes: first=%d, want 1", f.FirstHole)
	}

	bad := map[string]func(url.Values){
		"negative holes": func(v url.Values) { v.Set("holes_played", "-1") },
		"huge holes":     func(v url.Values) { v.Set("holes_played", "2000000000") },
		"10 holes":       func(v url.Values) { v.Set("holes_played", "10") },
		"missing player": func(v url.Values) { v.Del("player_id") },
		"missing tee":    func(v url.Values) { v.Set("tee_id", "abc") },
		"score zero":     func(v url.Values) { v.Set("hole_3", "0") },
		"score too high": func(v url.Values) { v.Set("hole_3", "16") },
		"score missing":  func(v url.Values) { v.Del("hole_18") },
		"bad nine":       func(v url.Values) { v.Set("holes_played", "9"); v.Set("nine", "middle") },
	}
	for name, mutate := range bad {
		v := validRound(18)
		mutate(v)
		if _, msg := parseRoundForm(newForm(v)); msg == "" {
			t.Errorf("%s: accepted, want validation error", name)
		}
	}
}

func TestParseTee(t *testing.T) {
	ok := url.Values{"name": {"Gelb"}, "gender": {"M"}, "course_rating": {"71.2"}, "slope_rating": {"128"}, "par": {"72"}}
	if _, msg := parseTee(newForm(ok), 1); msg != "" {
		t.Fatalf("valid tee rejected: %s", msg)
	}
	bad := map[string][2]string{
		"gender":  {"gender", "Q"},
		"slope":   {"slope_rating", "200"},
		"cr":      {"course_rating", "nan"},
		"par":     {"par", "5"},
		"no name": {"name", "   "},
	}
	for name, kv := range bad {
		v := url.Values{}
		for k, vals := range ok {
			v[k] = vals
		}
		v.Set(kv[0], kv[1])
		if _, msg := parseTee(newForm(v), 1); msg == "" {
			t.Errorf("%s: accepted, want validation error", name)
		}
	}
}

func TestCleanName(t *testing.T) {
	if n, msg := cleanName("  Chris  "); msg != "" || n != "Chris" {
		t.Errorf("got %q %q", n, msg)
	}
	if _, msg := cleanName(strings.Repeat("ä", maxNameLen+1)); msg == "" {
		t.Error("overlong name accepted")
	}
}
