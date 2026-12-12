# Feraxia Music engine

This fork of [MySpotify](https://github.com/margbug01/MySpotify) adds a Windows entry point for a Feraxia feasibility test. Modified 2026-12-13. The fork is licensed under the GNU AGPL v3. See LICENSE and licenses/ for notices. The upstream application remains available through the root package.

Using unofficial Spotify interfaces can break or lead to account restrictions. Sign in only through Spotify in the local WebView2 window with an account you control. The engine uses the platform player for protected media. It stops on a license denial. Never supply a password, token or cookie to the bridge.

## Development

Use Go 1.27.5 on Windows amd64 with WebView2 installed. Run from this repository.

```powershell
go mod download
go mod verify
go test ./internal/... ./cmd/feraxia
go build -trimpath -buildvcs=false -o build/feraxia-music-engine.exe ./cmd/feraxia
```

The parent passes one argument, a lowercase SHA-256 hex digest of the authenticated Feraxia user ID. A mutex restricts the interactive Windows session to one engine. WebView2 and the upstream DPAPI cookie store use a separate local profile per digest. Never share a running engine across Feraxia identities. Disconnect before discarding a Spotify profile. Close stdin to end a session or send shutdown. There is no independent tray or update check.

## Protocol 1

Private standard input and output carry one UTF-8 JSON object per line. Requests have a positive numeric id, method and optional params object. Process one command at a time and route unsolicited playback.state events independently. For example:

```json
{"id":1,"method":"initialize"}
{"id":2,"method":"search","params":{"query":"Yellow"}}
{"id":3,"method":"shutdown"}
```

- Use status and auth.connect after disclosing the account risk. Poll status for connected. The native surface handle is for the parent process only. auth.disconnect clears the local session.
- Search also supports search.artists and search.lists. Use home, browse, detail (uri), library, library.liked, library.save (uri and enabled), playlist.create (name) and playlist.add (uri and uris).
- playback.play accepts uris from the current catalogue and an optional zero-based index. Use playback.pause, playback.resume, playback.previous, playback.next, playback.repeat and playback.shuffle (enabled). Set value for playback.seek (ms), playback.volume (0–1) and playback.speed (0.5–3).
- queue returns the tracks, play order and current position. queue.add and queue.next accept uris. queue.move takes index and to in play order, queue.remove takes a play-order index, queue.clear clears upcoming entries, and queue.jump takes the original track index.
- video.enable and lyrics.external take enabled. External lyric lookups are off by default. If enabled, song metadata can reach NetEase and LRCLIB. lyrics and transcript return upstream lines and words timed in nanoseconds. playback.state reports positionMs, songMs and durationMs in milliseconds. Check that position actually advances before recording a listen.

This is a development build. Protected track playback returned HTTP 403 during testing. Catalogue access, timed text and video podcast progress do not establish music playback eligibility.
