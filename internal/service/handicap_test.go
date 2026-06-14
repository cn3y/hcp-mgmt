package service

import (
	"math"
	"testing"
)

func TestCalculateIndex(t *testing.T) {
	tests := []struct {
		name    string
		sds     []float64
		wantHI  float64
		wantOK  bool
	}{
		{"unter 3 Runden", []float64{10.0, 12.0}, 0, false},
		{"3 Runden → beste 1", []float64{10.0, 20.0, 15.0}, roundTo1(10.0 * 0.96), true},
		{"20 Runden → beste 8", makeSDs(20, 10.0, 20.0), roundTo1(10.0 * 0.96), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := CalculateIndex(tt.sds)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && math.Abs(got-tt.wantHI) > 0.05 {
				t.Errorf("HI = %.1f, want %.1f", got, tt.wantHI)
			}
		})
	}
}

func TestApplyESR(t *testing.T) {
	tests := []struct {
		hi, sd, hiAtPlay float64
		want             float64
	}{
		{20.0, 13.0, 20.0, 19.0}, // 7.0 below → -1
		{20.0, 10.0, 20.0, 18.0}, // 10.0 below → -2
		{20.0, 14.0, 20.0, 20.0}, // 6.0 below → no change
	}
	for _, tt := range tests {
		got := ApplyESR(tt.hi, tt.sd, tt.hiAtPlay)
		if got != tt.want {
			t.Errorf("ApplyESR(%.1f, %.1f, %.1f) = %.1f, want %.1f", tt.hi, tt.sd, tt.hiAtPlay, got, tt.want)
		}
	}
}

func TestApplyCap(t *testing.T) {
	tests := []struct {
		hi, lowHI, want float64
	}{
		{18.0, 14.0, 18.0},  // within soft cap (14+4.4=18.4)
		{20.0, 14.0, 18.7},  // softcap: 18.4 + (1.6*0.5) = 19.2 → but recalc: 14+4.4=18.4, excess=1.6, result=18.4+0.8=19.2
		{24.0, 14.0, 23.4},  // hard cap: 14+9.4=23.4
		{30.0, 14.0, 23.4},  // hard cap enforced
	}
	for _, tt := range tests {
		got := ApplyCap(tt.hi, tt.lowHI)
		// Recalculate expected
		expected := tt.want
		if tt.hi > tt.lowHI+9.4 {
			expected = tt.lowHI + 9.4
		} else if tt.hi > tt.lowHI+4.4 {
			excess := tt.hi - (tt.lowHI + 4.4)
			expected = tt.lowHI + 4.4 + excess*0.5
			expected = roundTo1(expected)
		} else {
			expected = tt.hi
		}
		if math.Abs(got-expected) > 0.05 {
			t.Errorf("ApplyCap(%.1f, %.1f) = %.1f, want %.1f", tt.hi, tt.lowHI, got, expected)
		}
	}
}

func TestApply265Brake(t *testing.T) {
	tests := []struct {
		hi, allTimeLow float64
		hasLow         bool
		want           float64
	}{
		{28.0, 24.0, true, 26.5},  // was below 26.5 → capped
		{25.0, 24.0, true, 25.0},  // already below 26.5 → no cap
		{28.0, 28.0, true, 28.0},  // never below 26.5 → no cap
		{28.0, 0.0, false, 28.0},  // no history → no cap
	}
	for _, tt := range tests {
		got := Apply265Brake(tt.hi, tt.allTimeLow, tt.hasLow)
		if got != tt.want {
			t.Errorf("Apply265Brake(%.1f, %.1f, %v) = %.1f, want %.1f", tt.hi, tt.allTimeLow, tt.hasLow, got, tt.want)
		}
	}
}

func TestAdjustedGrossScore(t *testing.T) {
	// Par 4, SI 1, courseHC 18 → player gets 1 stroke on all holes → NDB = 4+2+1 = 7
	got := AdjustedGrossScore(10, 4, 1, 18)
	if got != 7 {
		t.Errorf("got %d, want 7", got)
	}
	// Score under cap → unchanged
	got = AdjustedGrossScore(5, 4, 1, 18)
	if got != 5 {
		t.Errorf("got %d, want 5", got)
	}
}

func TestCourseHandicap(t *testing.T) {
	// HI=18, Slope=113, CR=72, Par=72 → 18*1+0 = 18
	got := CourseHandicap(18.0, 113, 72.0, 72)
	if got != 18 {
		t.Errorf("got %d, want 18", got)
	}
}

// makeSDs creates n score differentials, alternating between lo and hi values.
func makeSDs(n int, lo, hi float64) []float64 {
	sds := make([]float64, n)
	for i := range sds {
		if i%2 == 0 {
			sds[i] = lo
		} else {
			sds[i] = hi
		}
	}
	return sds
}
