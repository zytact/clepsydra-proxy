package quotahistory

import (
	"reflect"
	"testing"
	"time"
)

var pollStart = time.Date(2026, 12, 13, 14, 17, 0, 0, time.UTC)

func pollAt(n int) time.Time {
	return pollStart.Add(time.Duration(n) * Interval)
}

func resetIn(at time.Time, lead time.Duration) *time.Time {
	reset := at.Add(lead)
	return &reset
}

func fiveHour(id string, used float64, reset *time.Time) Window {
	return Window{ID: id, UsedPercent: used, ResetsAt: reset, WindowSeconds: fiveHourSeconds}
}

func readingOf(authID string, at time.Time, windows ...Window) Reading {
	return Reading{At: at, Provider: "claude", AuthID: authID, AuthIndex: "index-" + authID, Windows: windows}
}

func observePolls(polls ...[]Reading) [][]IdleWindow {
	var tracker IdleTracker
	due := make([][]IdleWindow, 0, len(polls))
	for _, poll := range polls {
		due = append(due, tracker.Observe(poll))
	}
	return due
}

func dueWindowIDs(due [][]IdleWindow) [][]string {
	ids := make([][]string, len(due))
	for i, poll := range due {
		ids[i] = []string{}
		for _, window := range poll {
			ids[i] = append(ids[i], window.AuthID+"/"+window.WindowID)
		}
	}
	return ids
}

func TestIdleTrackerStartsAWindowOnItsSecondIdleReading(t *testing.T) {
	due := observePolls(
		[]Reading{readingOf("a", pollAt(0), fiveHour("five-hour", 0, nil))},
		[]Reading{readingOf("a", pollAt(1), fiveHour("five-hour", 0, nil))},
	)
	want := [][]IdleWindow{nil, {{Provider: "claude", AuthID: "a", AuthIndex: "index-a", WindowID: "five-hour"}}}
	if !reflect.DeepEqual(due, want) {
		t.Fatalf("due = %+v, want %+v", due, want)
	}
}

func TestIdleTrackerStartsOncePerIdleStretch(t *testing.T) {
	idle := func(n int) []Reading { return []Reading{readingOf("a", pollAt(n), fiveHour("five-hour", 0, nil))} }
	used := []Reading{readingOf("a", pollAt(3), fiveHour("five-hour", 4, resetIn(pollAt(3), 4*time.Hour)))}
	got := dueWindowIDs(observePolls(idle(0), idle(1), idle(2), used, idle(4), idle(5)))
	want := [][]string{{}, {"a/five-hour"}, {}, {}, {}, {"a/five-hour"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("due = %v, want %v", got, want)
	}
}

func TestIdleTrackerReadsAMovingResetAsIdle(t *testing.T) {
	moving := func(n int, lead time.Duration) []Reading {
		return []Reading{readingOf("a", pollAt(n), fiveHour("gemini-5h", 0, resetIn(pollAt(n), lead)))}
	}
	got := dueWindowIDs(observePolls(moving(0, 5*time.Hour), moving(1, 5*time.Hour-90*time.Second)))
	want := [][]string{{}, {"a/gemini-5h"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("due = %v, want %v", got, want)
	}
}

func TestIdleTrackerLeavesStartedWindowsAlone(t *testing.T) {
	startedAt := pollAt(0)
	fixedReset := resetIn(startedAt, 5*time.Hour)
	for name, polls := range map[string][][]Reading{
		"started at a poll with nothing used yet": {
			{readingOf("a", pollAt(0), fiveHour("gemini-5h", 0, fixedReset))},
			{readingOf("a", pollAt(1), fiveHour("gemini-5h", 0, fixedReset))},
		},
		"reset an hour away with nothing used": {
			{readingOf("a", pollAt(0), fiveHour("five-hour", 0, resetIn(pollAt(0), time.Hour)))},
			{readingOf("a", pollAt(1), fiveHour("five-hour", 0, resetIn(pollAt(1), time.Hour)))},
		},
		"used but no reset reported": {
			{readingOf("a", pollAt(0), fiveHour("five-hour", 1, nil))},
			{readingOf("a", pollAt(1), fiveHour("five-hour", 1, nil))},
		},
		"weekly window idle": {
			{readingOf("a", pollAt(0), Window{ID: "seven-day", WindowSeconds: weekSeconds})},
			{readingOf("a", pollAt(1), Window{ID: "seven-day", WindowSeconds: weekSeconds})},
		},
		"failed read between idle reads": {
			{readingOf("a", pollAt(0), fiveHour("five-hour", 0, nil))},
			{{At: pollAt(1), Provider: "claude", AuthID: "a", Error: "access token expired"}},
			{readingOf("a", pollAt(2), fiveHour("five-hour", 0, nil))},
		},
	} {
		for i, poll := range observePolls(polls...) {
			if len(poll) != 0 {
				t.Errorf("%s: poll %d started %+v", name, i, poll)
			}
		}
	}
}

func TestIdleTrackerTracksEachAccountAndWindowApart(t *testing.T) {
	poll := func(n int) []Reading {
		return []Reading{
			readingOf("a", pollAt(n), fiveHour("gemini-5h", 0, resetIn(pollAt(n), 5*time.Hour)), fiveHour("3p-5h", 0, nil)),
			readingOf("b", pollAt(n), fiveHour("five-hour", 0, nil)),
		}
	}
	got := dueWindowIDs(observePolls(poll(0), poll(1)))
	want := [][]string{{}, {"a/gemini-5h", "a/3p-5h", "b/five-hour"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("due = %v, want %v", got, want)
	}
}
