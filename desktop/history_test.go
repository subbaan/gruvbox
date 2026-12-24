package desktop

import (
	"testing"
	"time"

	"github.com/subbaan/gruvbox/groove"
)

func TestHistoryIsInDateOrder(t *testing.T) {
	u := mixUI(t, 3)
	now := time.Now()
	old := groove.CaptureGroove(u.session.Project, "made last week")
	old.Saved = now.Add(-7 * 24 * time.Hour)
	u.recordGroove("first")
	u.addRecent(old) // as when a mix brings in a favourite
	u.recordGroove("last")
	list := newestFirst(u.history.recent)
	if len(list) != 3 || list[0].Label != "last" || list[1].ID != old.ID || list[2].Label != "first" {
		t.Fatalf("recent is out of order: %v", list)
	}
	for _, s := range list {
		if s.Saved.Before(now) {
			t.Errorf("%q has the time it was made, not heard", s.Label)
		}
	}

	// Starred late, but made first; the file's own order is left alone.
	newer := groove.CaptureGroove(u.session.Project, "newer")
	u.toggleFavourite(newer)
	u.toggleFavourite(old)
	if list := newestFirst(u.history.favourites); list[0].ID != newer.ID || list[1].ID != old.ID {
		t.Fatal("favourites are out of order")
	}
	if u.history.favourites[0].ID != newer.ID {
		t.Fatal("sorting for display changed the saved order")
	}
}

func TestGrooveTime(t *testing.T) {
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.Local)
	for _, c := range []struct {
		ago  time.Duration
		want string
	}{
		{time.Hour, "00:30"},
		{3 * time.Hour, "1 Jan 22:30"}, // yesterday, though only hours ago
		{48 * time.Hour, "31 Dec 2025"},
	} {
		if got := grooveTime(now.Add(-c.ago), now); got != c.want {
			t.Errorf("%v ago: %q, want %q", c.ago, got, c.want)
		}
	}
}
