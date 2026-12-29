package music

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseFloatLoose(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want float64
	}{
		{"", 0},
		{"0", 0},
		{"1", 1},
		{"  12.5 ", 12.5},
		{"264,0", 264},
		{"not-a-number", 0},
	}

	for _, tc := range cases {
		if got := parseFloatLoose(tc.in); got != tc.want {
			t.Fatalf("parseFloatLoose(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestCanonicalizeName(t *testing.T) {
	t.Parallel()

	// U+FE0F variation selector, plus zero-width joiner U+200D and weird spacing.
	in := "Example  Playlist \uFE0F \u200D🎶"
	got := canonicalizeName(in)
	want := "Example Playlist 🎶"
	if got != want {
		t.Fatalf("canonicalizeName(%q) = %q, want %q", in, got, want)
	}
}

func TestParseBool(t *testing.T) {
	t.Parallel()

	if !parseBool("true") || !parseBool(" yes ") || !parseBool("1") {
		t.Fatalf("expected truthy values to parse true")
	}
	if parseBool("false") || parseBool("") || parseBool("0") || parseBool("no") {
		t.Fatalf("expected falsy values to parse false")
	}
}

func TestShouldRetryAppleScript(t *testing.T) {
	t.Parallel()

	if !shouldRetryAppleScript(errors.New("exit"), "AppleEvent timed out (-1712)") {
		t.Fatalf("expected timeout output to be retryable")
	}
	if shouldRetryAppleScript(context.DeadlineExceeded, "timed out") {
		t.Fatalf("context deadline should not be retried")
	}
	if shouldRetryAppleScript(errors.New("exit"), "Not authorised to send Apple events") {
		t.Fatalf("auth errors should not be retried")
	}
}

func BenchmarkCanonicalizeName(b *testing.B) {
	in := "Songs  I've been obsessed recently pt. 2 \uFE0F\u200D🎶"
	for i := 0; i < b.N; i++ {
		_ = canonicalizeName(in)
	}
}

func BenchmarkScoreMatchPlaylistSet(b *testing.B) {
	query := "chill morning"
	candidates := []string{
		"Chill Morning",
		"Morning Focus",
		"Deep Focus Mix",
		"Songs I've been obsessed recently pt. 2",
		"CHILL",
		"Chill Vibes",
		"Morning Chill Set",
		"Winddown",
		"Party Starters",
		"Jazz Study",
	}
	needle := strings.ToLower(canonicalizeName(query))
	for i, c := range candidates {
		candidates[i] = strings.ToLower(canonicalizeName(c))
	}
	for b.Loop() {
		for _, c := range candidates {
			_ = scoreMatch(needle, c)
		}
	}
}

func TestRunAppleScript_RetriesTransientThenSucceeds(t *testing.T) {
	origExec := runAppleScriptExec
	origSleep := sleepWithContextFn
	t.Cleanup(func() {
		runAppleScriptExec = origExec
		sleepWithContextFn = origSleep
	})

	attempts := 0
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		attempts++
		if attempts < 3 {
			return []byte("AppleEvent timed out (-1712)"), errors.New("boom")
		}
		return []byte("ok"), nil
	}
	sleepWithContextFn = func(context.Context, time.Duration) error { return nil }

	out, err := runAppleScript(context.Background(), `return "ok"`)
	if err != nil {
		t.Fatalf("runAppleScript: %v", err)
	}
	if out != "ok" {
		t.Fatalf("out=%q, want ok", out)
	}
	if attempts != 3 {
		t.Fatalf("attempts=%d, want 3", attempts)
	}
}

func TestRunAppleScript_FailFastOnPermanentError(t *testing.T) {
	origExec := runAppleScriptExec
	origSleep := sleepWithContextFn
	t.Cleanup(func() {
		runAppleScriptExec = origExec
		sleepWithContextFn = origSleep
	})

	attempts := 0
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		attempts++
		return []byte("Not authorised to send Apple events"), errors.New("boom")
	}
	sleepWithContextFn = func(context.Context, time.Duration) error { return nil }

	_, err := runAppleScript(context.Background(), `return "nope"`)
	if err == nil {
		t.Fatalf("expected error")
	}
	if attempts != 1 {
		t.Fatalf("attempts=%d, want 1", attempts)
	}
}

func TestListUserPlaylists_QueryAndLimit(t *testing.T) {
	origExec := playlistExec
	t.Cleanup(func() { playlistExec = origExec })

	playlistExec = func(context.Context) ([]byte, error) {
		return []byte(`[{"persistentID":"AA11","name":"Focus","smart":true,"genius":false},{"persistentID":"BB22","name":"Deep Focus","smart":false,"genius":false},{"persistentID":"CC33","name":"Party","smart":false,"genius":true}]`), nil
	}

	got, err := ListUserPlaylists(context.Background(), "focus", 1)
	if err != nil {
		t.Fatalf("ListUserPlaylists: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len(got)=%d, want 1", len(got))
	}
	if got[0].PersistentID != "AA11" || got[0].Name != "Focus" || !got[0].Smart || got[0].Genius {
		t.Fatalf("unexpected playlist: %+v", got[0])
	}
}

func TestSearchUserPlaylists_Ranking(t *testing.T) {
	origExec := playlistExec
	t.Cleanup(func() { playlistExec = origExec })

	library := []UserPlaylist{
		{PersistentID: "1", Name: "Chill"},
		{PersistentID: "2", Name: "Chill Vibes"},
		{PersistentID: "3", Name: "Super Chill Mix"},
		{PersistentID: "4", Name: "Party"},
	}
	for _, tc := range []struct {
		name      string
		query     string
		playlists []UserPlaylist
		wantIDs   []string
	}{
		{name: "exact before prefix and contains", query: " chill ", playlists: library, wantIDs: []string{"1", "2", "3"}},
		{name: "prefix", query: "chill v", playlists: library, wantIDs: []string{"2"}},
		{name: "subsequence", query: "spr chll", playlists: library, wantIDs: []string{"3"}},
		{name: "shorter name breaks score tie", query: "chill", playlists: []UserPlaylist{
			{PersistentID: "long", Name: "Chill Weekend"},
			{PersistentID: "short", Name: "Chill Mix"},
		}, wantIDs: []string{"short", "long"}},
		{name: "name order breaks length tie", query: "chill", playlists: []UserPlaylist{
			{PersistentID: "B", Name: "Chill B"},
			{PersistentID: "A", Name: "Chill A"},
		}, wantIDs: []string{"A", "B"}},
		{name: "equal names preserve library order", query: "chill", playlists: []UserPlaylist{
			{PersistentID: "first", Name: "CHILL"},
			{PersistentID: "second", Name: "Chill"},
		}, wantIDs: []string{"first", "second"}},
		{name: "no match", query: "missing", playlists: library},
	} {
		t.Run(tc.name, func(t *testing.T) {
			playlistExec = func(context.Context) ([]byte, error) {
				return json.Marshal(tc.playlists)
			}
			got, err := SearchUserPlaylists(context.Background(), tc.query)
			if err != nil {
				t.Fatalf("SearchUserPlaylists: %v", err)
			}
			if len(got) != len(tc.wantIDs) {
				t.Fatalf("matches=%v, want IDs %v", got, tc.wantIDs)
			}
			for i, id := range tc.wantIDs {
				if got[i].PersistentID != id {
					t.Fatalf("result[%d]=%q, want %q", i, got[i].PersistentID, id)
				}
			}
		})
	}
}

func TestListAirPlayDevices_ParsesFields(t *testing.T) {
	fakeLibrary(t, `while read -r request; do echo "$request" "!unsupported"; done`)
	origExec := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = origExec })

	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		return []byte(`[{"name":"Bedroom","kind":"HomePod","available":true,"selected":true,"active":true,"volume":35,"networkAddress":"192.168.1.12","persistentID":"PID1"},{"name":"Kitchen","kind":"Apple TV","available":false,"selected":false,"active":false,"volume":0,"networkAddress":"","persistentID":""}]`), nil
	}

	got, err := ListAirPlayDevices(context.Background())
	if err != nil {
		t.Fatalf("ListAirPlayDevices: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got)=%d, want 2", len(got))
	}
	if !got[0].Available || !got[0].Selected || got[0].Volume != 35 {
		t.Fatalf("unexpected first device: %+v", got[0])
	}
	if got[1].Volume != 0 || got[1].NetworkAddress != "" || got[1].PersistentID != "" {
		t.Fatalf("unexpected second device parsing: %+v", got[1])
	}
}

func TestGetNowPlaying_SelectedOutputsAndDeviceFailure(t *testing.T) {
	fakeLibrary(t, `while read -r request; do echo "$request" "!unsupported"; done`)
	origExec := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = origExec })

	calls := 0
	runAppleScriptExec = func(_ context.Context, script string) ([]byte, error) {
		calls++
		if strings.Contains(script, "set ps to (player state as text)") {
			return []byte("playing\t12.5\ttrue\tall\tFocus\tPL123\tTrack\tArtist\tAlbum\t240.0\tT123"), nil
		}
		if strings.Contains(script, "every AirPlay device") {
			return []byte(`[{"name":"Bedroom","kind":"HomePod","available":true,"selected":true,"active":true,"volume":35,"networkAddress":"","persistentID":"B1"},{"name":"Kitchen","kind":"HomePod","available":true,"selected":false,"active":false,"volume":30,"networkAddress":"","persistentID":"K1"}]`), nil
		}
		t.Fatalf("unexpected script call: %s", script)
		return nil, nil
	}

	np, err := GetNowPlaying(context.Background())
	if err != nil {
		t.Fatalf("GetNowPlaying: %v", err)
	}
	if np.PlayerState != "playing" || np.Track.Name != "Track" || np.Track.DurationS != 240 {
		t.Fatalf("unexpected now playing payload: %+v", np)
	}
	if len(np.Outputs) != 1 || np.Outputs[0].Name != "Bedroom" {
		t.Fatalf("selected outputs=%+v, want only Bedroom", np.Outputs)
	}
	if calls != 2 {
		t.Fatalf("calls=%d, want 2", calls)
	}

	runAppleScriptExec = func(_ context.Context, script string) ([]byte, error) {
		if strings.Contains(script, "set ps to (player state as text)") {
			return []byte("paused\t0\tfalse\toff\t\t\t\t\t\t0\t"), nil
		}
		if strings.Contains(script, "every AirPlay device") {
			return nil, errors.New("boom")
		}
		return nil, errors.New("unexpected script")
	}

	np, err = GetNowPlaying(context.Background())
	if err != nil {
		t.Fatalf("GetNowPlaying with device error: %v", err)
	}
	if len(np.Outputs) != 0 {
		t.Fatalf("outputs=%v, want empty when device listing fails", np.Outputs)
	}
}

func TestGetPlaybackSnapshot_RequiresCompleteDeviceState(t *testing.T) {
	fakeLibrary(t, `while read -r request; do echo "$request" "!unsupported"; done`)
	origExec := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = origExec })

	runAppleScriptExec = func(_ context.Context, script string) ([]byte, error) {
		switch {
		case strings.Contains(script, "set ps to (player state as text)"):
			return []byte("playing\t12.5\ttrue\tall\tFocus\tPL123\tTrack\tArtist\tAlbum\t240.0\tT123"), nil
		case strings.Contains(script, "every AirPlay device"):
			return []byte(`[{"name":"Bedroom","kind":"HomePod","available":true,"selected":true,"active":true,"volume":35,"networkAddress":"","persistentID":"B1"},{"name":"Kitchen","kind":"HomePod","available":true,"selected":false,"active":false,"volume":30,"networkAddress":"","persistentID":"K1"}]`), nil
		default:
			t.Fatalf("unexpected script call: %s", script)
			return nil, nil
		}
	}

	snapshot, err := GetPlaybackSnapshot(context.Background())
	if err != nil {
		t.Fatalf("GetPlaybackSnapshot: %v", err)
	}
	if len(snapshot.Devices) != 2 || len(snapshot.NowPlaying.Outputs) != 1 || snapshot.NowPlaying.Outputs[0].Name != "Bedroom" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}

	runAppleScriptExec = func(_ context.Context, script string) ([]byte, error) {
		if strings.Contains(script, "set ps to (player state as text)") {
			return []byte("paused\t0\tfalse\toff\t\t\t\t\t\t0\t"), nil
		}
		return nil, errors.New("device lookup failed")
	}

	snapshot, err = GetPlaybackSnapshot(context.Background())
	if err == nil || snapshot.NowPlaying.PlayerState != "paused" {
		t.Fatalf("snapshot=%+v err=%v, want partial player state and device error", snapshot, err)
	}
}

func TestPlayPause_UsesMusicToggle(t *testing.T) {
	origExec := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = origExec })

	runAppleScriptExec = func(_ context.Context, script string) ([]byte, error) {
		if !strings.Contains(script, "playpause") {
			t.Fatalf("script does not toggle playback: %s", script)
		}
		return nil, nil
	}

	if err := PlayPause(context.Background()); err != nil {
		t.Fatalf("PlayPause: %v", err)
	}
}

func TestPlaylistMetadataJSONPreservesNames(t *testing.T) {
	orig := playlistExec
	t.Cleanup(func() { playlistExec = orig })
	for _, name := range []string{"Focus\tMix", "Focus\nMix", "Focus\r\nMix", " \t ", "quote\" slash\\ nul\x00 café 東京 🎵", ""} {
		t.Run(name, func(t *testing.T) {
			want := []UserPlaylist{{PersistentID: "A1", Name: name, Smart: true, Genius: false}, {PersistentID: "B2", Name: "Other", Smart: false, Genius: true}}
			raw, err := json.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			playlistExec = func(context.Context) ([]byte, error) { return raw, nil }
			got, err := ListUserPlaylists(context.Background(), "", 0)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got=%+v want=%+v err=%v", got, want, err)
			}
		})
	}
}

func TestPlaylistMetadataRejectsMalformedRecords(t *testing.T) {
	orig := playlistExec
	t.Cleanup(func() { playlistExec = orig })
	valid := `{"persistentID":"A1","name":"Focus","smart":false,"genius":true}`
	for _, raw := range []string{"", "null", "{}", "[null]", "[] []", "[", `[{"persistentID":"A1","name":"Focus"}]`,
		`[{"persistentID":"","name":"Focus","smart":false,"genius":false}]`,
		`[{"persistentID":"A1","name":null,"smart":false,"genius":false}]`,
		`[{"persistentID":"A1","name":"Focus","smart":"false","genius":false}]`,
		`[` + valid + `,{"name":"other"}]`,
	} {
		t.Run(raw, func(t *testing.T) {
			playlistExec = func(context.Context) ([]byte, error) { return []byte(raw), nil }
			got, err := ListUserPlaylists(context.Background(), "focus", 1)
			if err == nil || got != nil {
				t.Fatalf("accepted malformed record: %+v err=%v", got, err)
			}
		})
	}
}
