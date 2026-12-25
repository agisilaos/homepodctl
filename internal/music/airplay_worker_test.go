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

const deviceReply = `[{"name":" Desk ","kind":"HomePod","available":true,"selected":false,"active":false,"volume":0,"networkAddress":"AA","persistentID":"ID"}]`
const serveDevice = `while read -r request; do echo "$request" '` + deviceReply + `'; done`

func deviceWorker(t *testing.T, script string) string {
	t.Helper()
	old := runAppleScriptExec
	t.Cleanup(func() { runAppleScriptExec = old })
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		return nil, errors.New("unexpected AppleScript fallback")
	}
	return fakeLibrary(t, script)
}

func TestAirPlayFreshness(t *testing.T) {
	dir := deviceWorker(t, `read -r request
 test "$request" = D1 || exit 1
 echo "$request" '`+deviceReply+`'
 read -r request
 test "$request" = 2 || exit 1
 echo "$request" '`+focusReply+`'
 read -r request
 echo "$request" '[{"name":"Mac","kind":"computer","available":true,"selected":true,"active":true,"volume":63,"networkAddress":"missing value","persistentID":"M"}]'
 read -r request
 echo "$request" '[]'`)
	got, err := ListAirPlayDevices(t.Context())
	if err != nil || len(got) != 1 || got[0] != (AirPlayDevice{Name: "Desk", Kind: "HomePod", Available: true, NetworkAddress: "AA", PersistentID: "ID"}) {
		t.Fatal(got, err)
	}
	if p, e := ListUserPlaylists(t.Context(), "", 0); e != nil || len(p) != 1 || p[0].Name != "Focus" {
		t.Fatal(p, e)
	}
	got, err = ListAirPlayDevices(t.Context())
	if err != nil || len(got) != 1 || got[0] != (AirPlayDevice{Name: "Mac", Kind: "computer", Available: true, Selected: true, Active: true, Volume: 63, NetworkAddress: "missing value", PersistentID: "M"}) {
		t.Fatal(got, err)
	}
	if got, err = ListAirPlayDevices(t.Context()); err != nil || got != nil {
		t.Fatal(got, err)
	}
	if b, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(b) != "started\n" {
		t.Fatal(string(b), e)
	}
}

func TestAirPlayMissingProperties(t *testing.T) {
	for _, key := range []string{"name", "kind", "available", "selected", "active", "volume", "networkAddress", "persistentID"} {
		t.Run(key, func(t *testing.T) {
			broken := strings.Replace(deviceReply, `"`+key+`"`, `"other"`, 1)
			deviceWorker(t, `while read -r request; do echo "$request" '`+broken+`'; done`)
			got, err := ListAirPlayDevices(t.Context())
			if got != nil || err == nil || !strings.Contains(err.Error(), "device metadata") {
				t.Fatal(got, err)
			}
		})
	}
}

func TestAirPlayPermissions(t *testing.T) {
	for _, code := range []string{"-1743", "-1744"} {
		deviceWorker(t, `read -r request
 echo "$request" '!`+code+`'
 `+serveDevice)
		got, err := ListAirPlayDevices(t.Context())
		var se *ScriptError
		if got != nil || !errors.As(err, &se) || !strings.Contains(se.Output, code) || !strings.Contains(se.Output, "not permitted") {
			t.Fatal(got, err)
		}
		if got, err = ListAirPlayDevices(t.Context()); err != nil || len(got) != 1 {
			t.Fatal(got, err)
		}
	}
}

func TestAirPlayRecovery(t *testing.T) {
	for _, failure := range []string{"exit 1", `printf '%s [{' "$request"`, `echo "1 []"`} {
		t.Run(failure, func(t *testing.T) {
			deviceWorker(t, `if [ ! -e attempted ]; then
 read -r request
 : > attempted
 `+failure+`
 exit 1
 fi
 `+serveDevice)
			if d, e := ListAirPlayDevices(t.Context()); e != nil || len(d) != 1 || d[0].Name != "Desk" {
				t.Fatal(d, e)
			}
		})
	}
}

func TestAirPlayCancellation(t *testing.T) {
	dir := deviceWorker(t, `if [ ! -e waiting ]; then
 read -r request
 : > waiting
 exec /bin/sleep 30
 fi
 `+serveFocus)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := ListAirPlayDevices(ctx); done <- e }()
	waitForDeviceWorker(t, dir, done)
	queued, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	if _, e := ListUserPlaylists(queued, "", 0); !errors.Is(e, context.DeadlineExceeded) {
		t.Errorf("queued playlist: %v", e)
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
	if p, e := ListUserPlaylists(t.Context(), "", 0); e != nil || len(p) != 1 {
		t.Fatal(p, e)
	}
}

func TestAirPlayFallbackIsPerRequest(t *testing.T) {
	for _, code := range []string{"-1700", "-1701", "-1728", "-600", "-609", "unsupported"} {
		t.Run(code, func(t *testing.T) {
			deviceWorker(t, `read -r request
 echo "$request" '!`+code+`'
 `+serveDevice)
			calls := 0
			runAppleScriptExec = func(_ context.Context, script string) ([]byte, error) {
				if !strings.Contains(script, "every AirPlay device") {
					t.Fatal("wrong fallback script")
				}
				calls++
				return []byte(`[{"name":"Kitchen","kind":"HomePod","available":true,"selected":true,"active":false,"volume":17,"networkAddress":"AA","persistentID":"ID"}]`), nil
			}
			if got, e := ListAirPlayDevices(t.Context()); e != nil || len(got) != 1 || got[0].Name != "Kitchen" || !got[0].Selected || got[0].Volume != 17 {
				t.Fatal(got, e)
			}
			if got, e := ListAirPlayDevices(t.Context()); e != nil || len(got) != 1 || got[0].Name != "Desk" || calls != 1 {
				t.Fatal(got, e, calls)
			}
		})
	}
}

func TestAirPlayFallbackCancellation(t *testing.T) {
	deviceWorker(t, `read -r request; echo "$request" '!-600'`)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		cancel()
		return []byte("partial"), errors.New("signal: killed")
	}
	got, err := ListAirPlayDevices(ctx)
	var se *ScriptError
	if got != nil || !errors.Is(err, context.Canceled) || !errors.As(err, &se) || se.Output != "partial" {
		t.Fatal(got, err)
	}
}

func TestAirPlayCustomRunner(t *testing.T) {
	dir := t.TempDir()
	const script = `#!/bin/sh
printf '%s\n' '[{"name":"Custom","kind":"TV","available":true,"selected":false,"active":false,"volume":10,"networkAddress":"AA","persistentID":"ID"}]'
`
	if err := os.WriteFile(filepath.Join(dir, "osascript"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	got, err := ListAirPlayDevices(t.Context())
	if err != nil || len(got) != 1 || got[0].Name != "Custom" {
		t.Fatal(got, err)
	}
}

func TestAirPlayQueuedCancellationLeavesPlaylistRunning(t *testing.T) {
	dir := deviceWorker(t, `read -r request
 : > waiting
 while [ ! -e release ]; do /bin/sleep 0.01; done
 echo "$request" '`+focusReply+`'
 `+serveDevice)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		p, e := ListUserPlaylists(ctx, "", 0)
		if e == nil && (len(p) != 1 || p[0].Name != "Focus") {
			e = errors.New("unexpected playlist")
		}
		done <- e
	}()
	waitForDeviceWorker(t, dir, done)
	queued, stop := context.WithTimeout(ctx, 50*time.Millisecond)
	defer stop()
	if _, e := ListAirPlayDevices(queued); !errors.Is(e, context.DeadlineExceeded) {
		t.Errorf("queued device read: %v", e)
	}
	if e := os.WriteFile(filepath.Join(dir, "release"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if d, e := ListAirPlayDevices(ctx); e != nil || len(d) != 1 || d[0].Name != "Desk" {
		t.Fatal(d, e)
	}
	if b, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(b) != "started\n" {
		t.Fatal(string(b), e)
	}
}

func waitForDeviceWorker(t *testing.T, dir string, done <-chan error) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		if _, e := os.Stat(filepath.Join(dir, "waiting")); e == nil {
			break
		}
		select {
		case e := <-done:
			t.Fatal("early return", e)
		case <-deadline:
			t.Fatal("worker did not start")
		case <-time.After(time.Millisecond):
		}
	}
}

func TestAirPlayFallbackParity(t *testing.T) {
	const records = `[{"name":"Living\tRoom\nWest","kind":"HomePod","available":true,"selected":false,"active":true,"volume":42,"networkAddress":"EXAMPLE_ADDRESS","persistentID":"ID"}]`
	deviceWorker(t, `read -r request
 printf '%s %s\n' "$request" '`+records+`'
 read -r request
 echo "$request" '!-1701'`)
	runAppleScriptExec = func(context.Context, string) ([]byte, error) { return []byte(records), nil }
	want := AirPlayDevice{Name: "Living\tRoom\nWest", Kind: "HomePod", Available: true, Active: true, Volume: 42, NetworkAddress: "EXAMPLE_ADDRESS", PersistentID: "ID"}
	for _, path := range []string{"native", "fallback"} {
		d, e := ListAirPlayDevices(t.Context())
		if e != nil || len(d) != 1 || d[0] != want {
			t.Fatalf("%s: %+v %v", path, d, e)
		}
	}
}

func TestAirPlayRejectsAmbiguousFallback(t *testing.T) {
	deviceWorker(t, `read -r request; echo "$request" '!-1701'`)
	runAppleScriptExec = func(context.Context, string) ([]byte, error) {
		return []byte("Living\tRoom\tHomePod\ttrue\tfalse\ttrue\t42\tEXAMPLE_ADDRESS\tID\n"), nil
	}
	if d, e := ListAirPlayDevices(t.Context()); e == nil || d != nil {
		t.Fatalf("accepted shifted fields: %+v", d)
	}
}

func TestAirPlayMalformedRecordRecovery(t *testing.T) {
	for _, broken := range []string{"[{}]", focusReply, `[{"volume":"loud"}]`, deviceReply[:len(deviceReply)-1] + ",{}]"} {
		dir := deviceWorker(t, `if [ ! -e attempted ]; then
 : > attempted
 while read -r request; do echo "$request" '`+broken+`'; done
 fi
 `+serveDevice)
		d, e := ListAirPlayDevices(t.Context())
		if e != nil || len(d) != 1 || d[0].Name != "Desk" {
			t.Fatalf("expected fresh device after restart: %+v %v", d, e)
		}
		if starts, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(starts) != "started\nstarted\n" {
			t.Fatalf("expected one restart: %q %v", starts, e)
		}
	}
}

func TestAirPlayPermanentMalformedRecord(t *testing.T) {
	dir := deviceWorker(t, `while read -r request; do echo "$request" '[{}]'; done`)
	got, err := ListAirPlayDevices(t.Context())
	var backend *ScriptError
	if got != nil || !errors.As(err, &backend) || !strings.Contains(err.Error(), "device metadata") {
		t.Errorf("want device backend error: %v %v", got, err)
	}
	if starts, e := os.ReadFile(filepath.Join(dir, "starts")); e != nil || string(starts) != "started\nstarted\n" {
		t.Fatalf("expected one restart: %q %v", starts, e)
	}
}

func TestAirPlayEmptyScriptDiscovery(t *testing.T) {
	deviceWorker(t, `read -r request; echo "$request" '!unsupported'`)
	runAppleScriptExec = func(context.Context, string) ([]byte, error) { return nil, nil }
	if got, e := ListAirPlayDevices(t.Context()); e != nil || got != nil {
		t.Fatal(got, e)
	}
}
