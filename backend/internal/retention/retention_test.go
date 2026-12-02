package retention

import (
	"testing"
	"time"
)

func TestValid(t *testing.T) {
	cases := map[int]bool{
		0: true, 30: true, 90: true, 365: true,
		1: false, 7: false, 29: false, 31: false, 45: false, 89: false,
		91: false, 180: false, 364: false, 366: false, 730: false, -1: false, -90: false,
	}
	for days, want := range cases {
		if got := Valid(days); got != want {
			t.Errorf("Valid(%d) = %v, want %v", days, got, want)
		}
	}
}

func TestCutoff(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		days   int
		want   time.Time
		wantOK bool
	}{
		{Forever, time.Time{}, false},
		{30, time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC), true},
		{90, time.Date(2026, 9, 2, 10, 0, 0, 0, time.UTC), true},
		{365, time.Date(2025, 12, 1, 10, 0, 0, 0, time.UTC), true},
		{45, time.Time{}, false},
	}
	for _, tc := range cases {
		got, ok := Cutoff(now, tc.days)
		if ok != tc.wantOK || !got.Equal(tc.want) {
			t.Errorf("Cutoff(%v, %d) = %v, %v, want %v, %v", now, tc.days, got, ok, tc.want, tc.wantOK)
		}
	}
}
