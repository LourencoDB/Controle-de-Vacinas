package main

import (
	"testing"
	"time"
)

func TestCalendar(t *testing.T) {
	for _, v := range []struct {
		birth string
		m     int
		want  string
	}{{"2024-01-31", 1, "2024-02-29"}, {"2025-01-31", 1, "2025-02-28"}, {"2024-12-31", 2, "2025-02-28"}, {"2024-02-29", 12, "2025-02-28"}, {"2026-01-15", 15, "2027-04-15"}} {
		if got := addMonths(parseDate(v.birth), v.m).Format(dateLayout); got != v.want {
			t.Errorf("%s + %d = %s, esperado %s", v.birth, v.m, got, v.want)
		}
	}
	for _, v := range []struct {
		days   int
		status string
	}{{-1, "late"}, {0, "today"}, {1, "soon"}, {30, "soon"}, {31, "future"}} {
		if s, _ := classify(v.days); s != v.status {
			t.Errorf("%d: %s", v.days, s)
		}
	}
	_ = time.UTC
}
