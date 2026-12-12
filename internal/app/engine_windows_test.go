package app

import (
	"testing"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// Playback cannot accept arbitrary media URLs or a different session's tracks.
func TestUnknownQueueSource(t *testing.T) {
	e := new(engine)
	e.pl = &player.Player{}
	e.profile = &spotify.Profile{}
	if _, err := e.control("playback.play", params{URIs: []string{"file:///private"}}); err == nil || e.pl.Current() != nil {
		t.Fatal("unknown source played")
	}
}

// No profile path may escape the per-user directory.
func TestInvalidProfile(t *testing.T) {
	if RunEngine("../another") == nil {
		t.Fatal("accepted relative profile path")
	}
}
