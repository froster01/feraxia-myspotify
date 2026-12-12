package player

import (
	"slices"
	"testing"
	"vinyl/internal/spotify"
)

// Removing a shuffled item cannot remove the current song or restore the item on unshuffle.
func TestRemoveUpcoming(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}})
	p.order = []int{3, 1, 0, 2}
	p.at, p.track, p.shuffle = 1, &p.queue[1], true
	if p.RemoveUpcoming(1, false) || !p.RemoveUpcoming(2, false) || !slices.Equal(played(p), []string{"4", "2", "3"}) {
		t.Fatal(played(p))
	}
	p.ToggleShuffle()
	if !slices.Equal(played(p), []string{"2", "3", "4"}) || p.at != 0 {
		t.Fatal(played(p))
	}
	if !p.RemoveUpcoming(1, true) || len(p.Queue()) != 1 || p.Current().ID != "2" {
		t.Fatal(played(p))
	}
	p.Disconnect()
	if len(p.Queue()) != 0 || p.Current() != nil {
		t.Fatal("profile retained")
	}
}
