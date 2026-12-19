package updatecheck

import (
	"context"
	"errors"
	"time"
	_ "time/tzdata" // Keep IANA time zones available in minimal container images.
)

// Summary exposes only cached, verified version information to the dashboard.
type Summary struct {
	UpdateAvailable bool      `json:"updateAvailable"`
	Version         string    `json:"version,omitempty"`
	CheckedAt       time.Time `json:"checkedAt"`
	LastAttemptAt   time.Time `json:"lastAttemptAt"`
	CheckFailed     bool      `json:"checkFailed"`
}

func (c *Checker) Summary() Summary {
	c.summaryMu.RLock()
	defer c.summaryMu.RUnlock()
	return c.summary
}

func (c *Checker) remember(result Result, err error) {
	c.summaryMu.Lock()
	defer c.summaryMu.Unlock()
	c.summary.LastAttemptAt = result.CheckedAt
	c.summary.CheckFailed = err != nil
	if err != nil {
		return // Retain the last verified update notice during an outage.
	}
	c.summary.CheckedAt = result.CheckedAt
	c.summary.UpdateAvailable = result.Verified && result.UpdateAvailable
	c.summary.Version = ""
	if c.summary.UpdateAvailable && result.Manifest != nil {
		c.summary.Version = result.Manifest.Version
	}
}

type Schedule struct {
	Enabled   bool
	Time      string
	OnStartup bool
}

func (s Schedule) Validate() error {
	parsed, err := time.Parse("15:04", s.Time)
	if err != nil || parsed.Format("15:04") != s.Time {
		return errors.New("update check time must use HH:MM (00:00–23:59)")
	}
	return nil
}

func (c *Checker) SetSchedule(schedule Schedule) {
	c.scheduleMu.Lock()
	defer c.scheduleMu.Unlock()
	c.schedule = &schedule
	if c.scheduleChanged != nil {
		close(c.scheduleChanged)
	}
	c.scheduleChanged = make(chan struct{})
}

func (c *Checker) currentSchedule() (Schedule, <-chan struct{}) {
	c.scheduleMu.Lock()
	defer c.scheduleMu.Unlock()
	if c.scheduleChanged == nil {
		c.scheduleChanged = make(chan struct{})
	}
	if c.schedule == nil {
		return Schedule{Enabled: true, Time: "00:00", OnStartup: true}, c.scheduleChanged
	}
	return *c.schedule, c.scheduleChanged
}

// nextCheckAt uses the first occurrence of a local time on each day. During
// the spring clock change, a missing time runs at the next available minute.
func nextCheckAt(now time.Time, location *time.Location, clock string) time.Time {
	local := now.In(location)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	for {
		end := day.AddDate(0, 0, 1)
		for candidate := day; candidate.Before(end); candidate = candidate.Add(time.Minute) {
			if candidate.Format("15:04") >= clock {
				if candidate.After(now) {
					return candidate
				}
				break
			}
		}
		day = end
	}
}

// RunDaily applies schedule changes without restarting the service.
func (c *Checker) RunDaily(ctx context.Context, location *time.Location, report func(error)) {
	if c.manifestURL == nil {
		return
	}
	check := func() {
		checkCtx, cancel := context.WithTimeout(ctx, time.Minute)
		_, err := c.Check(checkCtx)
		cancel()
		if err != nil && ctx.Err() == nil && report != nil {
			report(err)
		}
	}
	schedule, _ := c.currentSchedule()
	if schedule.Enabled && schedule.OnStartup && ctx.Err() == nil {
		check()
	}
	for {
		if ctx.Err() != nil {
			return
		}
		schedule, changed := c.currentSchedule()
		if !schedule.Enabled {
			select {
			case <-ctx.Done():
				return
			case <-changed:
				continue
			}
		}
		timer := time.NewTimer(time.Until(nextCheckAt(time.Now(), location, schedule.Time)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-changed:
			timer.Stop()
		case <-timer.C:
			current, _ := c.currentSchedule()
			if current == schedule && current.Enabled {
				check()
			}
		}
	}
}
