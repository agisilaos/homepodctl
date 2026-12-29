package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

func TestNegativeVolumeDoesNotConsumeNumericRoom(t *testing.T) {
	r := recordPlayBackend(t)
	cfg := &native.Config{Defaults: native.DefaultsConfig{Backend: "airplay"}}
	for _, flag := range []string{"--value=-1", "--volume=-3"} {
		out, recovered := captureStdoutAndRecover(t, func() { cmdVolume(t.Context(), cfg, "volume", []string{flag, "55", "Office", "--dry-run"}) })
		fatal, ok := recovered.(cliFatal)
		if !ok || classifyExitCode(fatal.err) != exitUsage || out != "" || len(r.calls) != 0 {
			t.Errorf("%s: output %q, error %v, calls %v", flag, out, recovered, r.calls)
		}
	}
}

func TestMissingRoomGuidance(t *testing.T) {
	recordPlayBackend(t)
	_, err := resolvePlayRequest(t.Context(), &native.Config{}, []string{"Focus", "--backend", "native"})
	if err == nil || !strings.Contains(err.Error(), "config set defaults.rooms") {
		t.Errorf("play: %v", err)
	}
	_, recovered := captureStdoutAndRecover(t, func() {
		cmdVolume(t.Context(), &native.Config{}, "volume", []string{"25", "--backend", "airplay", "--dry-run"})
	})
	fatal, ok := recovered.(cliFatal)
	if !ok || !strings.Contains(fatal.err.Error(), "config set defaults.rooms") {
		t.Errorf("volume: %v", recovered)
	}
}

func TestCanceledWatchSkipsRead(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := runStatusLoop(ctx, time.Second, func() error { t.Error("read after cancellation"); return nil })
	if err != nil {
		t.Fatal(err)
	}
}

func TestDeviceJSONPreservesSource(t *testing.T) {
	orig := playbackApp.devicesFn
	t.Cleanup(func() { playbackApp.devicesFn = orig })
	for _, command := range []string{"devices", "out list"} {
		t.Run(command, func(t *testing.T) {
			var devices []music.AirPlayDevice
			playbackApp.devicesFn = func(context.Context) ([]music.AirPlayDevice, error) { return devices, nil }
			render := func(args ...string) string {
				return captureStdout(t, func() {
					if command == "devices" {
						cmdDevices(t.Context(), args)
					} else {
						cmdOut(t.Context(), &native.Config{}, append([]string{"list"}, args...))
					}
				})
			}
			if got := strings.TrimSpace(render("--json")); got != "[]" {
				t.Errorf("empty list: %s", got)
			}
			devices = []music.AirPlayDevice{{Name: "Hall", NetworkAddress: "example.test"}}
			if got := render("--json"); strings.Contains(got, "example.test") {
				t.Errorf("address visible: %s", got)
			}
			if got := render("--json", "--include-network"); !strings.Contains(got, "example.test") {
				t.Errorf("address lost: %s", got)
			}
		})
	}
}

func TestMusicUnreachableMessages(t *testing.T) {
	for _, msg := range []string{
		"Can’t get application \"Music\"",
		"Cannot get application \"Music\"",
		"Application isn't running",
		"AirPlay device: Connection invalid",
		"Can't get user playlist: Connection invalid",
	} {
		err := &music.ScriptError{Err: errors.New("failed"), Output: msg}
		if got := inferStatusConnection(err); got.Music != "unreachable" || !strings.Contains(got.Message, "Open Music") {
			t.Errorf("%s: %+v", msg, got)
		}
	}
}
