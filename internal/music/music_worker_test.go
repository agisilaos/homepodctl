package music

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agisilaos/homepodctl/internal/playlisthelper"
)

// The live benchmark re-executes the test binary in place of the CLI.
func TestMain(m *testing.M) {
	if playlisthelper.IsChild() {
		if playlisthelper.Serve() != 0 {
			panic("Music helper failed")
		}
		return
	}
	playlisthelper.Enable()
	m.Run()
}

// Run a real subprocess with deterministic Music replies, without needing
// Automation access or editing the user's library.
func fakeLibrary(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	old := musicReader
	musicReader = newMusicReader(func() (*exec.Cmd, error) {
		cmd := exec.Command("/bin/sh", "-c", "echo started >> starts\n"+script)
		cmd.Dir = dir
		return cmd, nil
	})
	t.Cleanup(func() { musicReader.shutdown(); musicReader = old })
	return dir
}

const focusReply = `[{"persistentID":"ID","name":"Focus","smart":true,"genius":false}]`
const serveFocus = `while read -r request; do echo "$request" '` + focusReply + `'; done`

func TestPlaylistWorkerFreshness(t *testing.T) {
	dir := fakeLibrary(t, `read -r request
 echo "$request" '`+focusReply+`'
 read -r request
 echo "$request" '[{"persistentID":"ID","name":"Renamed","smart":false,"genius":true}]'
 read -r request
 echo "$request" '[]'`)
	got, err := ListUserPlaylists(t.Context(), "", 0)
	if err != nil || len(got) != 1 || got[0].Name != "Focus" || !got[0].Smart {
		t.Fatal(got, err)
	}
	got, err = SearchUserPlaylists(t.Context(), "renamed")
	if err != nil || len(got) != 1 || got[0].PersistentID != "ID" || !got[0].Genius || got[0].Smart {
		t.Fatal(got, err)
	}
	got, err = ListUserPlaylists(t.Context(), "", 0)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	starts, err := os.ReadFile(filepath.Join(dir, "starts"))
	if err != nil || string(starts) != "started\n" {
		t.Fatalf("expected one helper: %q %v", starts, err)
	}
}

func TestPlaylistWorkerDenied(t *testing.T) {
	old := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = old })
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		t.Fatal("permission denial must not fall back")
		return nil, nil
	}
	fakeLibrary(t, `read -r request
 echo "$request" '!-1743'
 `+serveFocus)
	got, err := SearchUserPlaylists(t.Context(), "focus")
	var script *ScriptError
	if got != nil || !errors.As(err, &script) || !strings.Contains(script.Output, "not permitted") || !strings.Contains(script.Output, "-1743") {
		t.Fatalf("permission error: %v %v", got, err)
	}
	// A later grant must take effect on the next read.
	got, err = SearchUserPlaylists(t.Context(), "focus")
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
}

func TestPlaylistWorkerRecovery(t *testing.T) {
	for _, failure := range []string{"exit 1", "printf '[{'", "echo corrupt"} {
		t.Run(failure, func(t *testing.T) {
			fakeLibrary(t, `if [ ! -e attempted ]; then
 read -r request
 : > attempted
 `+failure+`
 exit 1
 fi
 `+serveFocus)
			got, err := ListUserPlaylists(t.Context(), "", 0)
			if err != nil || len(got) != 1 || got[0].Name != "Focus" {
				t.Fatal(got, err)
			}
		})
	}
}

func TestPlaylistWorkerCancellation(t *testing.T) {
	dir := fakeLibrary(t, `if [ ! -e waiting ]; then
 read -r request
 : > waiting
 exec /bin/sleep 30
 fi
 `+serveFocus)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := ListUserPlaylists(ctx, "", 0); done <- err }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "waiting")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			<-done
			t.Fatal("worker didn't start")
		}
		time.Sleep(time.Millisecond)
	}
	queued, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	if _, err := SearchUserPlaylists(queued, "focus"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("queued request: %v", err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("active request: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation blocked")
	}
	got, err := ListUserPlaylists(t.Context(), "", 0)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
}

func TestPlaylistWorkerLimitsRestarts(t *testing.T) {
	dir := fakeLibrary(t, "read -r request; exit 1")
	got, err := ListUserPlaylists(t.Context(), "", 0)
	var script *ScriptError
	if got != nil || !errors.As(err, &script) {
		t.Fatalf("expected backend failure: %v %v", got, err)
	}
	starts, err := os.ReadFile(filepath.Join(dir, "starts"))
	if err != nil || string(starts) != "started\nstarted\n" {
		t.Fatalf("expected one restart: %q %v", starts, err)
	}
}

func TestPlaylistWorkerLargeReply(t *testing.T) {
	dir := fakeLibrary(t, "while read -r request; do printf '%s ' \"$request\"; /bin/cat rows; done")
	row := strings.Trim(focusReply, "[]")
	rows := "[" + strings.Repeat(row+",", 2000) + row + "]\n"
	if err := os.WriteFile(filepath.Join(dir, "rows"), []byte(rows), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ListUserPlaylists(t.Context(), "", 0)
	if err != nil || len(got) != 2001 {
		t.Fatalf("got %d rows: %v", len(got), err)
	}
}

// Opt in explicitly because this benchmark contacts the current Music library.
func BenchmarkLivePlaylistWorker(b *testing.B) {
	benchmarkLiveReader(b, "List", func(ctx context.Context) error {
		_, err := ListUserPlaylists(ctx, "", 0)
		return err
	})
	benchmarkLiveReader(b, "Search", func(ctx context.Context) error {
		_, err := SearchUserPlaylists(ctx, "a")
		return err
	})
}

func BenchmarkLiveAirPlayWorker(b *testing.B) {
	benchmarkLiveReader(b, "Devices", func(ctx context.Context) error {
		_, err := ListAirPlayDevices(ctx)
		return err
	})
}

// Check process identity outside the timed loop. A restart can otherwise
// turn a subsequent lookup into a first request without failing the read.
func currentMusicHelper(b *testing.B) *exec.Cmd {
	musicReader.gate <- struct{}{}
	cmd := musicReader.cmd
	<-musicReader.gate
	if cmd == nil {
		b.Fatal("native Music helper exited")
	}
	return cmd
}

func benchmarkLiveReader(b *testing.B, op string, lookup func(context.Context) error) {
	if os.Getenv("HOMEPODCTL_LIVE_BENCH") != "1" {
		b.Skip("requires live Music Automation access")
	}
	b.Cleanup(musicReader.shutdown)
	old := runAppleScriptExec
	b.Cleanup(func() { runAppleScriptExec = old })
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		return nil, errors.New("AppleScript fallback invalidates native benchmark")
	}
	read := func(b *testing.B) {
		if err := lookup(b.Context()); err != nil {
			b.Fatal(err)
		}
	}
	b.Run(op+"/First", func(b *testing.B) {
		musicReader.shutdown()
		for b.Loop() {
			read(b)
			b.StopTimer()
			currentMusicHelper(b)
			musicReader.shutdown()
			b.StartTimer()
		}
	})
	b.Run(op+"/Subsequent", func(b *testing.B) {
		read(b)
		first := currentMusicHelper(b)
		for b.Loop() {
			read(b)
		}
		if currentMusicHelper(b) != first {
			b.Fatal("native Music helper restarted during benchmark")
		}
	})
}

func TestPlaylistWorkerMusicNotRunning(t *testing.T) {
	fakeLibrary(t, `read -r request; echo "$request" '!-600'`)
	old := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = old })
	runAppleScriptExec = func(context.Context, string) ([]byte, error) { return []byte(focusReply), nil }
	got, err := ListUserPlaylists(t.Context(), "", 0)
	if err != nil || len(got) != 1 || got[0].Name != "Focus" {
		t.Fatal(got, err)
	}
}

func TestPlaylistWorkerExitsOnEOF(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("requires CoreServices")
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	cmd, err := musicReader.command()
	if err != nil {
		t.Fatal(err)
	}
	// An empty stdin models the parent exiting before any Music request.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, cmd.Path, cmd.Args[1:]...)
	child.Args[0] = cmd.Args[0]
	if out, err := child.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("helper exit: %v %s", err, out)
	}
}

func TestPlaylistWorkerAlreadyCanceled(t *testing.T) {
	dir := fakeLibrary(t, serveFocus)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ListUserPlaylists(ctx, "", 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "starts")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("launched helper for canceled request")
	}
}

func TestPlaylistWorkerReapsIdleExit(t *testing.T) {
	dir := fakeLibrary(t, `echo $$ > pid
 read -r request
 echo "$request" '`+focusReply+`'
 exit 0`)
	got, err := ListUserPlaylists(t.Context(), "", 0)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if err != nil || time.Now().After(deadline) {
			t.Fatalf("helper %d still present after exit: %v", pid, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPlaylistFallbackCancellation(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
	}{{"cancel", context.Canceled}, {"deadline", context.DeadlineExceeded}} {
		t.Run(tc.name, func(t *testing.T) {
			fakeLibrary(t, `while read -r request; do echo "$request" '!-600';done`)
			old := runAppleScriptExec
			t.Cleanup(func() { runAppleScriptExec = old })
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			called := false
			runAppleScriptExec = func(ctx context.Context, _ string) ([]byte, error) {
				called = true
				if tc.want == context.Canceled {
					cancel()
				}
				<-ctx.Done()
				return []byte("partial output"), errors.New("signal: killed")
			}
			got, err := SearchUserPlaylists(ctx, "focus")
			var backend *ScriptError
			if !called || got != nil || !errors.Is(err, tc.want) || !errors.As(err, &backend) || backend.Output != "partial output" {
				t.Fatalf("fallback=%t got=%v err=%v, want %v with diagnostics", called, got, err, tc.want)
			}
		})
	}
}

func TestPlaylistWorkerRejectsDuplicateReply(t *testing.T) {
	fakeLibrary(t, `if [ ! -e sent ];then
 : > sent
 read -r request
 echo "$request" '`+focusReply+`'
 echo "$request" '`+focusReply+`'
 fi
 while read -r request; do echo "$request" '[]';done`)
	first, err := ListUserPlaylists(t.Context(), "", 0)
	if err != nil || len(first) != 1 {
		t.Fatal(first, err)
	}
	got, err := ListUserPlaylists(t.Context(), "", 0)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("expected fresh empty list after duplicate: %v %v", got, err)
	}
}

// Importing music must not dispatch the private protocol on the host's behalf.
func TestMusicImportLeavesHostInControl(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "host")
	if output, err := exec.Command("go", "build", "-o", bin, "./testdata/host").CombinedOutput(); err != nil {
		t.Fatalf("build: %s %v", output, err)
	}
	cmd, err := playlisthelper.Command()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Path = bin
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "host" {
		t.Fatalf("host startup: %q %v", out, err)
	}
}

func TestLiveBenchmarkRejectsFallback(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "osascript"), []byte("#!/bin/sh\necho '[]'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("HOMEPODCTL_LIVE_BENCH", "1")
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, bench := range []string{"^BenchmarkLivePlaylistWorker$/List/First", "^BenchmarkLiveAirPlayWorker$/Devices/First"} {
		cmd := exec.CommandContext(t.Context(), bin, "-test.run=^$", "-test.bench="+bench, "-test.benchtime=1x")
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "AppleScript fallback") {
			t.Fatalf("expected benchmark to reject fallback: %v %s", err, out)
		}
	}
}

func TestReaderStatusDependsOnOperation(t *testing.T) {
	for _, tc := range []struct {
		label          string
		op             readOperation
		status, detail string
		fallback       bool
	}{
		{"playlist record failure", readPlaylists, "-1700", "playlist read failed (-1700)", false},
		{"unknown player property", readPlayer, "-1700", "", true},
		{"device dictionary", readDevices, "-1700", "", true},
		{"lookup dictionary", lookupPlaylist, "-1700", "", true},
		{"missing lookup", lookupPlaylist, "-1728", "Can't get user playlist", false},
		{"player timeout", readPlayer, "-1712", "AppleEvent timed out", false},
		{"library timeout", readPlaylists, "-1712", "AppleEvent timed out", false},
		{"unexpected device status", readDevices, "-12345", "device read failed (-12345)", false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			fakeLibrary(t, `while read -r request; do echo "$request" '!`+tc.status+`'; done`)
			data, err := musicReader.read(t.Context(), readRequest{operation: tc.op, playlistID: "0123456789ABCDEF"}, nil)
			if err == nil || errors.Is(err, errUseScript) != tc.fallback || !strings.Contains(string(data), tc.detail) {
				t.Fatalf("reply=%q error=%v", data, err)
			}
		})
	}
}
