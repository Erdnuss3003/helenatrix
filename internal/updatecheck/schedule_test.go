package updatecheck

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestNextMidnightBerlin(t *testing.T) {
	location, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		date  string
		hours time.Duration
	}{
		{"2026-09-15", 24}, {"2026-03-29", 23}, {"2026-10-25", 25}, {"2026-12-31", 24},
	} {
		now, err := time.ParseInLocation("2006-01-02", test.date, location)
		if err != nil {
			t.Fatal(err)
		}
		next := nextCheckAt(now, location, "00:00")
		if next.Sub(now) != test.hours*time.Hour || next.Hour() != 0 {
			t.Fatalf("%s: next midnight %v, duration %v", test.date, next, next.Sub(now))
		}
		if got := nextCheckAt(now.Add(time.Hour).UTC(), location, "00:00"); !got.Equal(next) {
			t.Fatalf("UTC input produced %v, want %v", got, next)
		}
	}
}

func TestConfiguredDailyTime(t *testing.T) {
	location, _ := time.LoadLocation("Europe/Berlin")
	for _, test := range []struct{ now, clock, want string }{
		{"2026-09-15T10:00:00+02:00", "18:45", "2026-09-15T18:45:00+02:00"},
		{"2026-09-15T18:45:00+02:00", "18:45", "2026-09-16T18:45:00+02:00"},
		{"2026-03-29T00:00:00+01:00", "02:30", "2026-03-29T03:00:00+02:00"},
		{"2026-10-25T02:40:00+02:00", "02:30", "2026-10-26T02:30:00+01:00"},
	} {
		now, _ := time.Parse(time.RFC3339, test.now)
		if got := nextCheckAt(now, location, test.clock).Format(time.RFC3339); got != test.want {
			t.Fatalf("got %s, want %s", got, test.want)
		}
	}
}

func TestDisabledOrNoStartupDoesNotContactServer(t *testing.T) {
	for _, schedule := range []Schedule{{Enabled: false, Time: "00:00", OnStartup: true}, {Enabled: true, Time: "00:00", OnStartup: false}} {
		called := make(chan struct{}, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called <- struct{}{}; w.WriteHeader(503) }))
		target, _ := url.Parse(server.URL)
		c := &Checker{manifestURL: target, client: server.Client()}
		c.SetSchedule(schedule)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); c.RunDaily(ctx, time.UTC, nil) }()
		select {
		case <-called:
			t.Error("unexpected automatic request")
		case <-time.After(30 * time.Millisecond):
		}
		c.SetSchedule(Schedule{Time: "14:00"})
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("scheduler failed to stop")
		}
		server.Close()
	}
}

func TestScheduleChangesWakeWaitingScheduler(t *testing.T) {
	c := &Checker{}
	_, changed := c.currentSchedule()
	c.SetSchedule(Schedule{Enabled: false, Time: "17:25"})
	select {
	case <-changed:
	default:
		t.Fatal("schedule change did not wake scheduler")
	}
	current, _ := c.currentSchedule()
	if current.Enabled || current.Time != "17:25" {
		t.Fatalf("unexpected schedule: %+v", current)
	}
}

func TestSummaryRetainsVerifiedUpdateOnFailureAndClearsWhenCurrent(t *testing.T) {
	c := &Checker{}
	checked := time.Now().UTC()
	c.remember(Result{Verified: true, UpdateAvailable: true, CheckedAt: checked, Manifest: &Manifest{Version: "v1.0.0.0"}}, nil)
	c.remember(Result{CheckedAt: checked.Add(time.Hour)}, errors.New("offline"))
	summary := c.Summary()
	if !summary.UpdateAvailable || !summary.CheckFailed || summary.Version != "v1.0.0.0" || !summary.CheckedAt.Equal(checked) {
		t.Fatalf("lost verified result: %+v", summary)
	}
	c.remember(Result{Verified: true, CheckedAt: checked.Add(2 * time.Hour)}, nil)
	if summary = c.Summary(); summary.UpdateAvailable || summary.CheckFailed || summary.Version != "" {
		t.Fatalf("stale update notice: %+v", summary)
	}
}

func TestDailyCheckOnStartupAndCancellation(t *testing.T) {
	requested := make(chan struct{}, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested <- struct{}{}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	target, _ := url.Parse(server.URL)
	c := &Checker{manifestURL: target, client: server.Client()}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); c.RunDaily(ctx, time.UTC, nil) }()
	select {
	case <-requested:
	case <-time.After(3 * time.Second):
		t.Fatal("no startup check")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("scheduler did not stop")
	}
	select {
	case <-requested:
		t.Fatal("unexpected repeated check")
	default:
	}
}
