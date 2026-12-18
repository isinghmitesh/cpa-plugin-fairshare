package main

import (
	"testing"
	"time"
)

func TestPace(t *testing.T) {
	setup(t, "")
	now := time.UnixMilli(1700000250000)
	at := func(age time.Duration, cost float64) event {
		return event{T: now.Add(-age).UnixMilli(), User: "alice", Cost: cost}
	}
	const minute = time.Minute
	for _, tc := range []struct {
		name     string
		events   []event
		limit    float64
		disabled bool
		rate     float64
		hit      time.Duration
	}{
		// At $6/hr, $37 looks 30 minutes away. The $31 leaves in 10 minutes.
		{"old spend expires", []event{at(290*minute, 31), at(5*minute, 6)}, 40, false, 6, 0},
		{"before expiry", []event{at(2*time.Hour, 22), at(0, 12)}, 40, false, 12, 30 * minute},
		{"after two expiries", []event{at(295*minute, 2), at(290*minute, 4), at(2*time.Hour, 10), at(0, 12)}, 40, false, 12, 90 * minute},
		{"exact expiry", []event{at(270*minute, 31), at(0, 6)}, 40, false, 6, 0},
		{"later hit after exact expiry", []event{at(270*minute, 22), at(0, 12)}, 40, false, 12, 140 * minute},
		{"one ms before expiry", []event{at(270*minute-time.Millisecond, 31), at(0, 6)}, 40, false, 6, 30 * minute},
		{"simultaneous expiries", []event{at(270*minute, 1), at(270*minute, 30), at(0, 6)}, 40, false, 6, 0},
		{"window edges", []event{at(window5h, 99), at(time.Hour, 10), at(time.Hour-time.Millisecond, 3), at(0, 9), at(-time.Millisecond, 99)}, 40, false, 12, 90 * minute},
		{"idle at 15 minutes", []event{at(55*minute, 20), at(15*minute, 1), at(0, 0)}, 40, false, 0, 0},
		{"active just inside 15 minutes", []event{at(55*minute, 8), at(15*minute-time.Millisecond, 2)}, 40, false, 10, 3 * time.Hour},
		{"empty", nil, 40, false, 0, 0},
		{"no limit", []event{at(0, 12)}, 0, false, 12, 0},
		{"at limit", []event{at(0, 40)}, 40, false, 0, 0},
		{"disabled", []event{at(0, 12)}, 40, true, 0, 0},
		{"sub-cent costs", []event{at(0, .002)}, .003, false, .002, 30 * minute},
		{"round up to next ms", []event{at(0, 11)}, 12, false, 11, 327273 * time.Millisecond},
		// Existing spend can cause a hit even when five hours at this rate is safe.
		{"temporary crossing", []event{at(0, 7)}, 40, false, 7, 16971429 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st.led.events["alice"] = tc.events
			r := reportFor(&user{Name: "alice", Limit5h: tc.limit, Disabled: tc.disabled}, now)
			var want int64
			if tc.hit > 0 {
				want = now.Add(tc.hit).UnixMilli()
			}
			if r.DollarsPerHour != tc.rate || r.Projected5hMS != want {
				t.Fatalf("got $%g/hr, hit %d, want $%g/hr, hit %d", r.DollarsPerHour, r.Projected5hMS, tc.rate, want)
			}
		})
	}
}

func TestPaceWhileBlockedForWeek(t *testing.T) {
	setup(t, "")
	now := time.UnixMilli(1700000250000)
	st.led.events["alice"] = []event{{T: now.Add(-window24h).UnixMilli(), Cost: 390}, {T: now.UnixMilli(), Cost: 12}}
	r := reportFor(&user{Name: "alice", Limit5h: 40, Limit7d: 400}, now)
	if r.Blocked == "" || r.Projected5hMS != 0 || r.DollarsPerHour != 0 {
		t.Fatalf("unexpected pace while blocked: %+v", r)
	}
}

func TestProjectionHorizon(t *testing.T) {
	now := time.UnixMilli(1700000250000)
	l := ledger{}
	if got := l.projected5h("alice", now, 0, 40, 8); got != now.Add(window5h).UnixMilli() {
		t.Fatalf("expected a hit exactly five hours ahead, got %d", got)
	}
	if got := l.projected5h("alice", now, 0, 40, 7.99); got != 0 {
		t.Fatalf("spend would level off before the limit, got %d", got)
	}
}
