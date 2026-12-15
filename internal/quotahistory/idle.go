package quotahistory

import "time"

const (
	idleReadingsBeforeStart = 2
	idleResetTolerance      = 3 * time.Minute
)

type IdleWindow struct {
	Provider  string
	AuthID    string
	AuthIndex string
	WindowID  string
}

type idleKey struct {
	authID   string
	windowID string
}

type idleStreak struct {
	readings int
	due      bool
}

type IdleTracker struct {
	streaks map[idleKey]idleStreak
}

func (t *IdleTracker) Observe(readings []Reading) []IdleWindow {
	streaks := map[idleKey]idleStreak{}
	var due []IdleWindow
	for _, reading := range readings {
		for _, window := range reading.Windows {
			if !idleFiveHourWindow(window, reading.At) {
				continue
			}
			key := idleKey{authID: reading.AuthID, windowID: window.ID}
			streak := t.streaks[key]
			streak.readings++
			if streak.readings >= idleReadingsBeforeStart && !streak.due {
				streak.due = true
				due = append(due, IdleWindow{
					Provider:  reading.Provider,
					AuthID:    reading.AuthID,
					AuthIndex: reading.AuthIndex,
					WindowID:  window.ID,
				})
			}
			streaks[key] = streak
		}
	}
	t.streaks = streaks
	return due
}

func idleFiveHourWindow(window Window, at time.Time) bool {
	if window.WindowSeconds != fiveHourSeconds || window.UsedPercent != 0 {
		return false
	}
	resetOfWindowStartedNow := at.Add(time.Duration(fiveHourSeconds) * time.Second)
	return window.ResetsAt == nil || !window.ResetsAt.Before(resetOfWindowStartedNow.Add(-idleResetTolerance))
}
