package music

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const lookupID = "0123456789ABCDEF"

func TestPlaylistLookupFreshness(t *testing.T) {
	dir := deviceWorker(t, `read -r r; test "$r" = Q0123456789abcdef:1 || exit 1
 printf '%s %s\n' "$r" '[" Focus\t🎧 "]'
 read -r r; test "$r" = Q0123456789abcdef:2 || exit 1
 echo "$r" '["Renamed"]'
 read -r r; echo "$r" '!-1728'
 read -r r; echo "$r" '["Restored"]'
 read -r r; test "$r" = D5 || exit 1
 echo "$r" '`+deviceReply+`'`)
	for _, want := range []string{"Focus\t🎧", "Renamed", "", "Restored"} {
		got, err := FindUserPlaylistNameByPersistentID(t.Context(), strings.ToLower(lookupID))
		if got != want {
			t.Fatalf("got %q, want %q (%v)", got, want, err)
		}
		if want == "" {
			var se *ScriptError
			if !errors.As(err, &se) || se.Uncertain || !strings.Contains(se.Output, "-1728") || !strings.Contains(se.Output, "user playlist") {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if d, e := ListAirPlayDevices(t.Context()); e != nil || len(d) != 1 {
		t.Fatal(d, e)
	}
	if b, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(b) != "started\n" {
		t.Fatal(string(b), e)
	}
}

func TestPlaylistLookupMissing(t *testing.T) {
	deviceWorker(t, `read -r r; echo "$r" '!-1728'`)
	name, err := FindUserPlaylistNameByPersistentID(t.Context(), lookupID)
	var se *ScriptError
	if name != "" || !errors.As(err, &se) || !strings.Contains(se.Output, "-1728") {
		t.Fatal(name, err)
	}
}

func TestPlaylistLookupCancellation(t *testing.T) {
	dir := deviceWorker(t, `if [ ! -e waiting ]; then
 read -r r; : >waiting; exec /bin/sleep 30
 fi
 `+serveFocus)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := FindUserPlaylistNameByPersistentID(ctx, lookupID); done <- e }()
	waitForDeviceWorker(t, dir, done)
	queued, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	if _, e := FindUserPlaylistNameByPersistentID(queued, lookupID); !errors.Is(e, context.DeadlineExceeded) {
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
	if rows, e := ListUserPlaylists(t.Context(), "", 0); e != nil || len(rows) != 1 {
		t.Fatal(rows, e)
	}
}

func TestPlaylistLookupRecovery(t *testing.T) {
	for label, bad := range map[string]string{
		"invalid UTF-8":  `printf '%s ["A\377B"]\n' "$r"`,
		"exit":           "exit 1",
		"partial":        `printf '%s [' "$r"`,
		"wrong ID":       `echo 'QFFFFFFFFFFFFFFFF:1 ["Stale"]'`,
		"wrong sequence": `echo 'Q0123456789ABCDEF:0 ["Stale"]'`,
		"null":           `echo "$r" '[null]'`,
		"multiple":       `echo "$r" '["One","Two"]'`,
		"wrong type":     `echo "$r" '[{}]'`,
	} {
		t.Run(label, func(t *testing.T) {
			dir := deviceWorker(t, `read -r r
 if [ ! -e attempted ]; then
 : >attempted
 `+bad+`
 exit 1
 fi
 echo "$r" '["Fresh"]'`)
			if got, e := FindUserPlaylistNameByPersistentID(t.Context(), lookupID); e != nil || got != "Fresh" {
				t.Fatal(got, e)
			}
			if b, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(b) != "started\nstarted\n" {
				t.Fatal(string(b), e)
			}
		})
	}
}

func TestPlaylistLookupDenied(t *testing.T) {
	deviceWorker(t, `read -r r; echo "$r" '!-1743'`)
	_, e := FindUserPlaylistNameByPersistentID(t.Context(), lookupID)
	var se *ScriptError
	if !errors.As(e, &se) || !strings.Contains(se.Output, "not permitted") {
		t.Fatal(e)
	}
}

func TestPlaylistLookupFallback(t *testing.T) {
	dir := deviceWorker(t, `while read -r r; do echo "$r" >>requests; echo "$r" '!-1700'; done`)
	for _, tc := range []struct{ id, quoted string }{
		{"", `""`},
		{"Short", `"Short"`},
		{"  " + lookupID, `"  0123456789ABCDEF"`},
		{"0123456789ABCDE\n", "\"0123456789ABCDE\n\""},
		{`x"\y`, `"x\"\\y"`},
		{lookupID, `"0123456789ABCDEF"`},
	} {
		id := tc.id
		calls := 0
		runAppleScriptExec = func(_ context.Context, s string) ([]byte, error) {
			calls++
			if !strings.Contains(s, "persistent ID is "+tc.quoted+")") {
				t.Fatalf("incorrect script for %q", id)
			}
			return []byte(" Name \n"), nil
		}
		if name, e := FindUserPlaylistNameByPersistentID(t.Context(), id); name != "Name" || e != nil || calls != 1 {
			t.Fatal(name, e, calls)
		}
	}
	if b, e := os.ReadFile(filepath.Join(dir, "requests")); e != nil || string(b) != "Q"+lookupID+":1\n" {
		t.Fatal(string(b), e)
	}
}

func TestPlaylistLookupFallbackCancellation(t *testing.T) {
	deviceWorker(t, `read -r r; echo "$r" '!unsupported'`)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		cancel()
		return []byte("partial"), errors.New("signal: killed")
	}
	if _, err := FindUserPlaylistNameByPersistentID(ctx, lookupID); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func BenchmarkLivePlaylistLookup(b *testing.B) {
	if os.Getenv("HOMEPODCTL_LIVE_BENCH") != "1" {
		b.Skip("requires live Music Automation access")
	}
	b.Cleanup(musicReader.shutdown)
	old := runAppleScriptExec
	b.Cleanup(func() { runAppleScriptExec = old })
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		return nil, errors.New("unexpected AppleScript fallback")
	}
	ctx := b.Context()
	rows, err := ListUserPlaylists(ctx, "", 1)
	if err != nil || len(rows) == 0 {
		b.Fatal("requires a user playlist", err)
	}
	first := currentMusicHelper(b)
	want := strings.TrimSpace(rows[0].Name)
	for b.Loop() {
		if name, err := FindUserPlaylistNameByPersistentID(ctx, rows[0].PersistentID); err != nil || name != want {
			b.Fatal("playlist lookup failed or playlist changed", err)
		}
	}
	if currentMusicHelper(b) != first {
		b.Fatal("native Music helper restarted during benchmark")
	}
}

func TestPlaylistLookupBenchmarkRejectsRestart(t *testing.T) {
	t.Setenv("HOMEPODCTL_LIVE_BENCH", "1")
	dir := fakeLibrary(t, `if [ ! -e primed ]; then
 read -r r; echo "$r" '[{"persistentID":"0123456789ABCDEF","name":"Focus","smart":true,"genius":false}]'
 : >primed
 read -r r; exit 1
 fi
 while read -r r; do echo "$r" '["Focus"]'; done`)
	var failed bool
	testing.Benchmark(func(b *testing.B) {
		defer func() { failed = b.Failed() }()
		BenchmarkLivePlaylistLookup(b)
	})
	if b, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(b) != "started\nstarted\n" {
		t.Fatalf("expected one replacement, got %q (%v)", b, e)
	}
	if !failed {
		t.Fatal("benchmark accepted a replacement helper")
	}
}

func TestPlaylistLookupInterleavedReads(t *testing.T) {
	dir := deviceWorker(t, `read -r r; test "$r" = Q0123456789ABCDEF:1 || exit 1
 echo "$r" '["First"]'
 read -r r; test "$r" = 2 || exit 1
 echo "$r" '`+focusReply+`'
 read -r r; test "$r" = Q0000000000000000:3 || exit 1
 echo "$r" '!-1728'
 read -r r; test "$r" = N4 || exit 1
 echo "$r" '`+stoppedReply+`'
 read -r r; test "$r" = QFEDCBA9876543210:5 || exit 1
 echo "$r" '["Last"]'`)
	ctx := t.Context()
	if name, err := FindUserPlaylistNameByPersistentID(ctx, lookupID); err != nil || name != "First" {
		t.Fatal(name, err)
	}
	if rows, err := ListUserPlaylists(ctx, "", 0); err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if _, err := FindUserPlaylistNameByPersistentID(ctx, "0000000000000000"); err == nil || !strings.Contains(err.Error(), "user playlist") {
		t.Fatal(err)
	}
	if now, err := getNowPlayingDetails(ctx); err != nil || now.PlayerState != "stopped" {
		t.Fatal(now, err)
	}
	if name, err := FindUserPlaylistNameByPersistentID(ctx, "FEDCBA9876543210"); err != nil || name != "Last" {
		t.Fatal(name, err)
	}
	if b, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(b) != "started\n" {
		t.Fatal(string(b), e)
	}
}
