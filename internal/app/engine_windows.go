package app

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
	"vinyl/internal/bridge"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

type engine struct {
	app
	pipe   *bridge.Writer
	tracks map[string]spotify.Track
}

var profileKey = regexp.MustCompile("^[a-f0-9]{64}$")
var contentURI = regexp.MustCompile("^spotify:(album|playlist|show|artist|track|episode):[A-Za-z0-9]{22}$")

// RunEngine keeps the MyGo event loop for sign-in, protected playback and the child video surface.
func RunEngine(key string) error {
	if !profileKey.MatchString(key) {
		return bridge.Invalid
	}
	name := "FeraxiaMusic-" + key
	lockName, err := windows.UTF16PtrFromString("Local\\FeraxiaMusicEngine")
	if err != nil {
		return err
	}
	mutex, err := windows.CreateMutex(nil, false, lockName)
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if err != nil {
		return err
	}
	mygo.App.SetName(name)
	dir, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	if err = os.Setenv("WEBVIEW2_USER_DATA_FOLDER", filepath.Join(dir, name, "WebView2")); err != nil {
		return err
	}
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--autoplay-policy=no-user-gesture-required --in-process-gpu --disable-gpu --disable-features=HardwareMediaKeyHandling,MediaSessionService")
	player.SpotifyOnly.Store(true)
	e := &engine{pipe: bridge.New(os.Stdout), tracks: make(map[string]spotify.Track)}
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		e.win = mygo.NewWindow(mygo.WindowOptions{
			Title: "Feraxia Music", Width: 640, Height: 360, Hidden: true, SkipTaskbar: true, TitleBarStyle: mygo.TitleBarHidden,
			Content: ui.View(func(c *ui.Context) {
				if e.pl != nil && e.pl.Video != nil {
					ui.WebView(c, e.pl.Video.View()).Grow(1).Label("Video")
				}
			}),
		})
		e.pl = player.New(e.win.Update)
		e.pl.NewWeb = player.NewWeb
		e.pl.NewVideo = func() (*player.Web, error) { return player.NewVideoWeb(e.win) }
		e.pl.Changed = func() { e.win.Invalidate() }
		spotify.RenewGuest = spotify.AnonymousIdentity
		spotify.Renew = func() (spotify.Identity, error) {
			if !hasAccountCookies() {
				return spotify.Identity{}, spotify.ErrSignedOut
			}
			return e.renewIdentity()
		}
		go e.serve()
	})
	return mygo.App.Run()
}

func (e *engine) serve() {
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				var snapshot any
				mygo.RunOnMain(func() {
					if e.profile != nil && e.pl.Current() != nil {
						snapshot = e.state()
					}
				})
				if snapshot != nil && e.pipe.Event("playback.state", snapshot) != nil {
					return
				}
			}
		}
	}()
	e.pipe.Serve(os.Stdin, e.handle)
	close(done)
	mygo.RunOnMain(func() {
		e.signin.gen++
		e.closeSignin()
		e.pl.CloseWeb()
		if e.pl.Video != nil {
			e.pl.Video.Close()
		}
		mygo.App.Quit()
	})
}

func (e *engine) state() any {
	p := e.pl
	_, loaded := p.Lyrics()
	return map[string]any{"track": p.Current(), "playing": p.Playing(), "loading": p.Loading(), "ready": p.Ready(), "failed": p.Err() != "", "licenseStatus": p.LicenseStatus(),
		"positionMs": p.Position().Milliseconds(), "songMs": p.SongPosition().Milliseconds(), "durationMs": p.Duration().Milliseconds(),
		"volume": p.Volume(), "speed": p.Rate(), "video": p.ShowsVideo(), "hasVideo": p.HasVideo(), "lyricsLoaded": loaded,
		"shuffle": p.Shuffle(), "repeat": p.Repeat()}
}

func (e *engine) remember(list []spotify.Track) {
	if len(e.tracks) > 10000 {
		clear(e.tracks)
	}
	for _, t := range list {
		e.tracks[t.URI()] = t
	}
}

type params struct {
	Query   string
	URI     string
	URIs    []string
	Index   int
	To      int
	Value   float64
	Enabled bool
	Name    string
}

func (e *engine) handle(r bridge.Request) (result any, err error) {
	var args params
	if bridge.Decode(r.Params, &args) != nil || len(args.Query) > 300 || len(args.URIs) > 1000 || len(args.Name) > 100 || (args.URI != "" && !contentURI.MatchString(args.URI)) {
		return nil, bridge.Invalid
	}
	var user string
	mygo.RunOnMain(func() {
		if e.profile != nil {
			user = e.profile.UserID
		}
	})
	switch r.Method {
	case "initialize":
		if user == "" && hasAccountCookies() {
			prof, err := keptAccount()
			if err == nil {
				mygo.RunOnMain(func() { e.profile = prof })
			}
		}
	case "auth.disconnect":
		mygo.RunOnMain(func() {
			e.signin.gen++
			e.closeSignin()
			e.pl.Disconnect()
			e.profile = nil
			e.signin.cookies = ""
		})
		forgetAccountCookies()
		spotify.SignOut()
		clear(e.tracks)
		return true, mygo.Cookies.Clear()
	case "search", "search.lists", "search.artists":
		q := strings.TrimSpace(args.Query)
		if q == "" {
			return nil, bridge.Invalid
		}
		if r.Method == "search.artists" {
			return spotify.SearchArtists(q, 50)
		}
		if r.Method == "search.lists" {
			a, p, s, err := spotify.SearchLists(q, 50)
			return map[string]any{"albums": a, "playlists": p, "shows": s}, err
		}
		tracks, err := spotify.Search(q, 50)
		e.remember(tracks)
		return tracks, err
	case "home":
		home, err := spotify.HomeFeed("")
		if home != nil {
			remember := func(items []spotify.HomeItem) {
				for _, item := range items {
					if item.Episode != nil {
						e.remember([]spotify.Track{*item.Episode})
					}
				}
			}
			remember(home.Shortcuts)
			for _, section := range home.Sections {
				remember(section.Items)
			}
		}
		return home, err
	case "browse":
		return spotify.Categories()
	case "detail":
		if strings.HasPrefix(args.URI, "spotify:artist:") {
			artist, err := spotify.ArtistDetail(args.URI)
			if artist != nil {
				e.remember(artist.TopTracks)
			}
			return artist, err
		}
		if !strings.HasPrefix(args.URI, "spotify:show:") && !strings.HasPrefix(args.URI, "spotify:album:") && !strings.HasPrefix(args.URI, "spotify:playlist:") {
			return nil, bridge.Invalid
		}
		list, err := spotify.PlaylistDetail(args.URI)
		if list != nil {
			e.remember(list.Tracks)
		}
		return list, err
	case "library", "library.save", "library.liked", "playlist.create", "playlist.add":
		if user == "" {
			return nil, bridge.Invalid
		}
		switch r.Method {
		case "library":
			return spotify.UserLibrary(user)
		case "library.liked":
			return spotify.LikedIDs()
		case "library.save":
			if args.URI == "" {
				return nil, bridge.Invalid
			}
			return true, spotify.Save(args.URI, args.Enabled)
		case "playlist.create":
			if strings.TrimSpace(args.Name) == "" {
				return nil, bridge.Invalid
			}
			return spotify.CreatePlaylist(user, args.Name)
		case "playlist.add":
			if !strings.HasPrefix(args.URI, "spotify:playlist:") || len(args.URIs) == 0 {
				return nil, bridge.Invalid
			}
			var ids []string
			for _, u := range args.URIs {
				if !contentURI.MatchString(u) || !strings.HasPrefix(u, "spotify:track:") {
					return nil, bridge.Invalid
				}
				ids = append(ids, strings.TrimPrefix(u, "spotify:track:"))
			}
			return true, spotify.AddToPlaylist(args.URI, ids...)
		}
	}
	mygo.RunOnMain(func() { result, err = e.control(r.Method, args) })
	return
}

func (e *engine) control(method string, a params) (any, error) {
	p := e.pl
	switch method {
	case "initialize", "status", "auth.connect":
		if method == "auth.connect" && e.profile == nil && !e.signin.shown {
			gen := e.signin.gen + 1
			e.loginWith(func(profile *spotify.Profile) {
				if e.signin.gen == gen {
					e.profile = profile
				}
			})
		}
		name := ""
		if e.profile != nil {
			name = e.profile.Nickname
		}
		return map[string]any{"protocol": 1, "connected": e.profile != nil, "connecting": e.signin.shown, "name": name, "surface": e.win.NativeHandle()}, nil
	case "playback.state":
		return e.state(), nil
	case "playback.play", "queue.add", "queue.next":
		if e.profile == nil {
			return nil, errors.New("disconnected")
		}
		if len(a.URIs) == 0 || a.Index < 0 || a.Index >= len(a.URIs) {
			return nil, bridge.Invalid
		}
		var list []spotify.Track
		for _, uri := range a.URIs {
			item, ok := e.tracks[uri]
			if !ok || !item.Playable() {
				return nil, bridge.Invalid
			}
			list = append(list, item)
		}
		switch method {
		case "queue.add":
			p.AddToQueue(list[0])
		case "queue.next":
			p.PlayNext(list[0])
		default:
			p.PlayQueue(list, a.Index)
		}
	case "playback.pause", "playback.resume":
		if p.Current() == nil {
			return nil, bridge.Invalid
		}
		if p.Playing() != (method == "playback.resume") {
			p.TogglePlay()
		}
	case "playback.seek":
		if a.Value < 0 || a.Value > float64(p.Duration().Milliseconds()) {
			return nil, bridge.Invalid
		}
		p.Seek(time.Duration(a.Value) * time.Millisecond)
	case "playback.volume":
		if a.Value < 0 || a.Value > 1 {
			return nil, bridge.Invalid
		}
		p.SetVolume(a.Value)
	case "playback.speed":
		if a.Value < 0.5 || a.Value > 3 {
			return nil, bridge.Invalid
		}
		p.SetRate(a.Value)
	case "playback.shuffle":
		if a.Enabled != p.Shuffle() {
			p.ToggleShuffle()
		}
	case "playback.repeat":
		p.CycleRepeat()
	case "playback.previous":
		p.Prev()
	case "playback.next":
		p.Next()
	case "video.enable":
		p.SetVideo(a.Enabled)
	case "queue":
		order, at := p.PlayOrder()
		return map[string]any{"tracks": append([]spotify.Track(nil), p.Queue()...), "order": append([]int(nil), order...), "at": at}, nil
	case "queue.jump":
		if a.Index < 0 || a.Index >= len(p.Queue()) {
			return nil, bridge.Invalid
		}
		p.Jump(a.Index)
	case "queue.remove":
		if !p.RemoveUpcoming(a.Index, false) {
			return nil, bridge.Invalid
		}
	case "queue.clear":
		_, at := p.PlayOrder()
		p.RemoveUpcoming(at+1, true)
	case "queue.move":
		if !p.MoveInQueue([]int{a.Index}, a.To) {
			return nil, bridge.Invalid
		}
	case "lyrics.external":
		player.SpotifyOnly.Store(!a.Enabled)
		p.RefreshLyrics()
	case "lyrics", "transcript":
		lines, loaded := p.Lyrics()
		return map[string]any{"loaded": loaded, "lines": lines, "timeUnit": "ns"}, nil
	default:
		return nil, bridge.Invalid
	}
	return e.state(), nil
}
