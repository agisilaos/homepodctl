package music

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestNowPlayingDetailsFollowPlayback(t *testing.T) {
	fakeLibrary(t, `while read -r r; do echo "$r" '!unsupported'; done`)
	old := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = old })
	cases := []struct {
		reply string
		want  NowPlaying
	}{
		{"stopped\n", NowPlaying{PlayerState: "stopped"}},
		{"playing\t12,75\ttrue\tone\t Mix 🎧 \tP1\t Song \t Artist \t Album \t240,25\tT1\n",
			NowPlaying{PlayerState: "playing", PlayerPositionS: 12.75, ShuffleEnabled: true, SongRepeat: "one", PlaylistName: "Mix 🎧", PlaylistID: "P1", Track: NowPlayingTrack{Name: "Song", Artist: "Artist", Album: "Album", DurationS: 240.25, PersistentID: "T1"}}},
		{"paused\t0.5\tfalse\tall\t\t\tLive\t\t\t0\tT2\n",
			NowPlaying{PlayerState: "paused", PlayerPositionS: 0.5, SongRepeat: "all", Track: NowPlayingTrack{Name: "Live", PersistentID: "T2"}}},
		{"stopped\t0\tfalse\toff\t\t\t\t\t\t0\t\n",
			NowPlaying{PlayerState: "stopped", SongRepeat: "off"}},
	}
	calls := 0
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		if calls >= len(cases) {
			t.Fatal("unexpected extra read")
		}
		reply := cases[calls].reply
		calls++
		return []byte(reply), nil
	}
	for _, tc := range cases {
		got, err := getNowPlayingDetails(t.Context())
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("got %+v (%v), want %+v", got, err, tc.want)
		}
	}
	if calls != len(cases) {
		t.Fatalf("got %d reads", calls)
	}
}

func TestNowPlayingMetadataFailureStopsBeforeDiscovery(t *testing.T) {
	old := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = old })
	dir := fakeLibrary(t, `while read -r r; do
 case "$r" in D*) : >discovery;; esac
 echo "$r" '!unsupported'
 done`)
	for _, failure := range []error{context.Canceled, context.DeadlineExceeded, errors.New("Music automation is not permitted (-1743)")} {
		calls := 0
		runAppleScriptExec = func(context.Context, string) ([]byte, error) { calls++; return []byte(failure.Error()), failure }
		got, err := GetNowPlaying(t.Context())
		var backend *ScriptError
		if !errors.As(err, &backend) || !errors.Is(err, failure) || backend.Output != failure.Error() || !reflect.DeepEqual(got, NowPlaying{}) {
			t.Fatalf("now playing %+v: %v", got, err)
		}
		snapshot, err := GetPlaybackSnapshot(t.Context())
		if !errors.Is(err, failure) || !reflect.DeepEqual(snapshot, PlaybackSnapshot{}) || calls != 2 {
			t.Fatalf("snapshot %+v: %v, reads %d", snapshot, err, calls)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "discovery")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected device worker start: %v", err)
	}
}

// Opt in because both benchmarks read the user's current Music session.
func BenchmarkLiveNowPlaying(b *testing.B) {
	if os.Getenv("HOMEPODCTL_LIVE_BENCH") != "1" {
		b.Skip("requires live Music Automation access")
	}
	b.Cleanup(musicReader.shutdown)
	old := runAppleScriptExec
	b.Cleanup(func() { runAppleScriptExec = old })
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		return nil, errors.New("AppleScript fallback invalidates native benchmark")
	}
	b.Run("Details", func(b *testing.B) {
		ctx := b.Context()
		for b.Loop() {
			state, err := getNowPlayingDetails(ctx)
			if err != nil || state.PlayerState == "" {
				b.Fatalf("reading player state: %v", err)
			}
		}
	})
	b.Run("Snapshot", func(b *testing.B) {
		ctx := b.Context()
		if _, err := GetPlaybackSnapshot(ctx); err != nil {
			b.Fatal(err)
		}
		for b.Loop() {
			snapshot, err := GetPlaybackSnapshot(ctx)
			if err != nil || snapshot.NowPlaying.PlayerState == "" {
				b.Fatalf("reading playback snapshot: %v", err)
			}
		}
	})
}

const songReply = `[{"State":"playing","Position":1.5,"Shuffle":true,"Repeat":"one","Playlist":"Mix\tOne","PlaylistID":"P","Name":"Part\tTwo","Artist":"A\nB","Album":"Album","Duration":123,"TrackID":"T"}]`
const stoppedReply = `[{"State":"stopped","Position":0,"Shuffle":false,"Repeat":"off","Playlist":"","PlaylistID":"","Name":"","Artist":"","Album":"","Duration":0,"TrackID":""}]`
const serveSong = `while read -r r; do printf '%s %s\n' "$r" '` + songReply + `'; done`

func TestNowPlayingTrackTransitions(t *testing.T) {
	dir := deviceWorker(t, `read -r r; test "$r" = N1 || exit 1
 printf '%s %s\n' "$r" '`+songReply+`'
 read -r r; test "$r" = D2 || exit 1
 echo "$r" '`+deviceReply+`'
 read -r r
 echo "$r" '`+stoppedReply+`'
 read -r r
 echo "$r" '[]'`)
	first, e := GetPlaybackSnapshot(t.Context())
	if e != nil || len(first.Devices) != 1 || first.NowPlaying.Track.PersistentID != "T" || first.NowPlaying.PlayerPositionS != 1.5 {
		t.Fatal(first, e)
	}
	next, e := GetNowPlaying(t.Context())
	if e != nil || !reflect.DeepEqual(next, NowPlaying{PlayerState: "stopped", SongRepeat: "off"}) {
		t.Fatal(next, e)
	}
	if b, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(b) != "started\n" {
		t.Fatal(string(b), e)
	}
}

func TestNowPlayingTabs(t *testing.T) {
	deviceWorker(t, `read -r r
 printf '%s %s\n' "$r" '`+songReply+`'
 read -r r; echo "$r" '!unsupported'`)
	calls := 0
	runAppleScriptExec = func(context.Context, string) ([]byte, error) { calls++; return []byte(songReply), nil }
	for i := 0; i < 2; i++ {
		v, e := getNowPlayingDetails(t.Context())
		if e != nil || calls != i || v.PlaylistName != "Mix\tOne" || v.PlaylistID != "P" || v.Track != (NowPlayingTrack{Name: "Part\tTwo", Artist: "A\nB", Album: "Album", DurationS: 123, PersistentID: "T"}) {
			t.Fatal(v, e, calls)
		}
	}
}

func TestNowPlayingMissingMetadata(t *testing.T) {
	deviceWorker(t, `read -r r; echo "$r" '`+stoppedReply+`'`)
	v, e := getNowPlayingDetails(t.Context())
	if e != nil || v.PlayerState != "stopped" || v.Track != (NowPlayingTrack{}) || v.PlaylistName != "" || v.PlaylistID != "" {
		t.Fatal(v, e)
	}
}

func TestNowPlayingCancellation(t *testing.T) {
	dir := deviceWorker(t, `if [ ! -e waiting ];then
 read -r r; : >waiting; exec /bin/sleep 30
 fi
 `+serveDevice)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := getNowPlayingDetails(ctx); done <- e }()
	waitForDeviceWorker(t, dir, done)
	queued, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	if _, e := getNowPlayingDetails(queued); !errors.Is(e, context.DeadlineExceeded) {
		t.Errorf("queued: %v", e)
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation blocked")
	}
	if d, e := ListAirPlayDevices(t.Context()); e != nil || len(d) != 1 {
		t.Fatal(d, e)
	}
}

func TestNowPlayingHelperRecovery(t *testing.T) {
	for _, bad := range []string{"exit 1", `printf '%s [{' "$r"`, `echo "D1 []"`, `echo "$r" '[{}]'`, `echo "$r" '` + focusReply + `'`} {
		t.Run(bad, func(t *testing.T) {
			dir := deviceWorker(t, `if [ ! -e attempted ]; then
 read -r r; : >attempted
 `+bad+`
 exit 1
 fi
 `+serveSong)
			if v, e := getNowPlayingDetails(t.Context()); e != nil || v.Track.PersistentID != "T" {
				t.Fatal(v, e)
			}
			if b, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(b) != "started\nstarted\n" {
				t.Fatal(string(b), e)
			}
		})
	}
}

func TestNowPlayingDenied(t *testing.T) {
	deviceWorker(t, `read -r r;echo "$r" '!-1743'
 `+serveSong)
	_, err := getNowPlayingDetails(t.Context())
	var se *ScriptError
	if !errors.As(err, &se) || !strings.Contains(se.Output, "not permitted") {
		t.Fatal(err)
	}
	if v, e := getNowPlayingDetails(t.Context()); e != nil || v.Track.PersistentID != "T" {
		t.Fatal(v, e)
	}
}

func TestNowPlayingRejectsAmbiguousLegacyReply(t *testing.T) {
	deviceWorker(t, `read -r r; echo "$r" '!unsupported'`)
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		return []byte("playing\t1\tfalse\toff\tMix\tPL\tPart\tTwo\tArtist\tAlbum\t123\tTRACK"), nil
	}
	v, e := getNowPlayingDetails(t.Context())
	if e == nil || !reflect.DeepEqual(v, NowPlaying{}) {
		t.Fatal(v, e)
	}
}

func TestNowPlayingFallbackCancellation(t *testing.T) {
	deviceWorker(t, `read -r r; echo "$r" '!unsupported'`)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		cancel()
		return []byte("partial"), errors.New("signal: killed")
	}
	_, e := getNowPlayingDetails(ctx)
	var se *ScriptError
	if !errors.Is(e, context.Canceled) || !errors.As(e, &se) || se.Output != "partial" {
		t.Fatal(e)
	}
}

func TestNowPlayingUnstableNoFallback(t *testing.T) {
	deviceWorker(t, `read -r r; echo "$r" '!changed'
 `+serveSong)
	v, e := getNowPlayingDetails(t.Context())
	var se *ScriptError
	if !errors.As(e, &se) || !strings.Contains(se.Output, "changed") || !reflect.DeepEqual(v, NowPlaying{}) {
		t.Fatal(v, e)
	}
	if next, e := getNowPlayingDetails(t.Context()); e != nil || next.Track.PersistentID != "T" {
		t.Fatal(next, e)
	}
}

func TestNowPlayingPartialFrameFailsClosed(t *testing.T) {
	dir := deviceWorker(t, `while read -r r; do printf '%s %s\n' "$r" '`+strings.Replace(songReply, `"Position":1.5`, `"Position":null`, 1)+`'; done`)
	v, err := getNowPlayingDetails(t.Context())
	var backend *ScriptError
	if !errors.As(err, &backend) || !reflect.DeepEqual(v, NowPlaying{}) {
		t.Fatal(v, err)
	}
	if starts, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(starts) != "started\nstarted\n" {
		t.Fatalf("expected one restart: %q, %v", starts, e)
	}
}

func TestNowPlayingReadsPositionAgainOnSameTrack(t *testing.T) {
	deviceWorker(t, `read -r r
 printf '%s %s\n' "$r" '`+songReply+`'
 read -r r
 printf '%s %s\n' "$r" '`+strings.Replace(songReply, "1.5", "9.5", 1)+`'`)
	for _, pos := range []float64{1.5, 9.5} {
		v, e := getNowPlayingDetails(t.Context())
		if e != nil || v.PlayerPositionS != pos || v.Track.PersistentID != "T" {
			t.Fatal(v, e)
		}
	}
}

func TestNowPlayingShortControls(t *testing.T) {
	deviceWorker(t, `while read -r r; do echo "$r" '!unsupported'; done`)
	for _, tc := range []struct {
		reply string
		want  NowPlaying
	}{
		{"paused\t12", NowPlaying{PlayerState: "paused", PlayerPositionS: 12}},
		{"playing\t2,5\ttrue", NowPlaying{PlayerState: "playing", PlayerPositionS: 2.5, ShuffleEnabled: true}},
		{"paused\t12\tfalse\toff", NowPlaying{PlayerState: "paused", PlayerPositionS: 12, SongRepeat: "off"}},
	} {
		runAppleScriptExec = func(context.Context, string) ([]byte, error) { return []byte(tc.reply + "\n"), nil }
		v, e := getNowPlayingDetails(t.Context())
		if e != nil || !reflect.DeepEqual(v, tc.want) {
			t.Errorf("%q: %+v %v", tc.reply, v, e)
		}
	}
}

func TestNowPlayingDeviceCancellation(t *testing.T) {
	dir := deviceWorker(t, `read -r r; printf '%s %s\n' "$r" '`+songReply+`'
 read -r r; test "$r" = D2 || exit 1; : >waiting; exec /bin/sleep 30`)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := GetNowPlaying(ctx); done <- e }()
	waitForDeviceWorker(t, dir, done)
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatalf("device phase returned %v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation blocked")
	}
}

func TestNowPlayingDeviceDeadline(t *testing.T) {
	deviceWorker(t, `read -r r; printf '%s %s\n' "$r" '`+songReply+`'
 read -r r; echo "$r" '!unsupported'`)
	runAppleScriptExec = func(context.Context, string) ([]byte, error) { return nil, context.DeadlineExceeded }
	if _, err := GetNowPlaying(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestNowPlayingInvalidControlsRecover(t *testing.T) {
	for _, value := range []string{"playing", "one"} {
		t.Run(value, func(t *testing.T) {
			bad := strings.Replace(songReply, `"`+value+`"`, `"invalid"`, 1)
			dir := deviceWorker(t, `if [ ! -e attempted ]; then
 read -r r; : >attempted; printf '%s %s\n' "$r" '`+bad+`'
 exit 1
 fi
 `+serveSong)
			v, e := getNowPlayingDetails(t.Context())
			if e != nil || v.PlayerState != "playing" || v.SongRepeat != "one" {
				t.Fatal(v, e)
			}
			if b, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(b) != "started\nstarted\n" {
				t.Fatal(string(b), e)
			}
		})
	}
}
