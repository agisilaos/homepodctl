package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
)

func TestWatchRefreshesReadDeadline(t *testing.T) {
	oldLook, oldNow := lookPath, playbackApp.nowPlayingFn
	t.Cleanup(func() { lookPath, playbackApp.nowPlayingFn = oldLook, oldNow })
	lookPath = func(string) (string, error) { return "osascript", nil }
	for _, cmd := range []string{"status", "now"} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := commandContext(t.Context(), cmd)
			defer cancel()
			time.AfterFunc(65*time.Second, cancel)
			reads := 0
			playbackApp.nowPlayingFn = func(read context.Context) (music.NowPlaying, error) {
				reads++
				if d, ok := read.Deadline(); !ok || time.Until(d) != 30*time.Second {
					t.Errorf("%s read %d deadline %v", cmd, reads, d)
				}
				return music.NowPlaying{PlayerState: "paused"}, nil
			}
			captureStdout(t, func() { cmdStatus(ctx, []string{"--watch", "31s", "--json"}) })
			if reads != 3 {
				t.Errorf("%s: got %d reads, want 3", cmd, reads)
			}
		})
	}
}

func TestAutomationWaitCanOutlastOneOffCommand(t *testing.T) {
	oldPlayer, oldStop := playbackApp.playerFn, playbackApp.stopFn
	t.Cleanup(func() { playbackApp.playerFn, playbackApp.stopFn = oldPlayer, oldStop })
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := commandContext(t.Context(), "automation")
		defer cancel()
		start := time.Now()
		playbackApp.playerFn = func(context.Context) (music.NowPlaying, error) {
			if time.Since(start) >= 31*time.Second {
				return music.NowPlaying{PlayerState: "playing"}, nil
			}
			return music.NowPlaying{PlayerState: "paused"}, nil
		}
		stopped := false
		playbackApp.stopFn = func(step context.Context) error {
			stopped = true
			if d, ok := step.Deadline(); !ok || time.Until(d) != 30*time.Second {
				t.Errorf("stop deadline %v", d)
			}
			return nil
		}
		plan := mustCompileAutomation(t, nil, &automationFile{Version: "1", Name: "slow", Steps: []automationStep{
			{Type: "wait", State: "playing", Timeout: "1m"}, {Type: "transport", Action: "stop"},
		}})
		if got := executeAutomationPlan(ctx, plan); !got.OK || !stopped || time.Since(start) != 31*time.Second {
			t.Fatalf("after %v: %+v", time.Since(start), got)
		}
	})
}

func TestAutomationWaitsShareExecutionDeadline(t *testing.T) {
	oldPlayer := playbackApp.playerFn
	t.Cleanup(func() { playbackApp.playerFn = oldPlayer })
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := commandContext(t.Context(), "automation")
		defer cancel()
		start := time.Now()
		playbackApp.playerFn = func(context.Context) (music.NowPlaying, error) {
			if time.Since(start) >= 9*time.Minute {
				return music.NowPlaying{PlayerState: "playing"}, nil
			}
			return music.NowPlaying{PlayerState: "paused"}, nil
		}
		plan := mustCompileAutomation(t, nil, &automationFile{Version: "1", Name: "limit", Steps: []automationStep{
			{Type: "wait", State: "playing", Timeout: "10m"}, {Type: "wait", State: "stopped", Timeout: "10m"},
		}})
		if got := executeAutomationPlan(ctx, plan); got.OK || !got.Steps[0].OK || got.Steps[1].Error != context.DeadlineExceeded.Error() || time.Since(start) != 15*time.Minute {
			t.Fatalf("after %v: %+v", time.Since(start), got)
		}
	})
}

func TestWaitTimeoutBoundsInFlightRead(t *testing.T) {
	oldPlayer := playbackApp.playerFn
	t.Cleanup(func() { playbackApp.playerFn = oldPlayer })
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		playbackApp.playerFn = func(ctx context.Context) (music.NowPlaying, error) {
			<-ctx.Done()
			return music.NowPlaying{}, ctx.Err()
		}
		start := time.Now()
		err := (automationWait{State: "playing", timeout: time.Second}).execute(ctx, nil)
		if err == nil || err.Error() != "wait timeout after 1s for state=playing" || time.Since(start) != time.Second {
			t.Fatalf("after %v: %v", time.Since(start), err)
		}
	})
}

func TestAutomationWaitSkipsDeviceDiscovery(t *testing.T) {
	r := recordPlayBackend(t)
	synctest.Test(t, func(t *testing.T) {
		playbackApp.nowPlayingFn = func(ctx context.Context) (music.NowPlaying, error) {
			<-ctx.Done()
			return music.NowPlaying{}, ctx.Err()
		}
		wait := automationWait{State: "playing", timeout: time.Second}
		if err := wait.execute(t.Context(), nil); err != nil || len(r.calls) != 1 || r.calls[0] != "player" {
			t.Fatalf("err=%v calls=%v", err, r.calls)
		}
	})
}

func TestOneSecondWaitObservesTransition(t *testing.T) {
	recordPlayBackend(t)
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		playbackApp.playerFn = func(context.Context) (music.NowPlaying, error) {
			if time.Since(start) < 200*time.Millisecond {
				return music.NowPlaying{PlayerState: "paused"}, nil
			}
			return music.NowPlaying{PlayerState: "playing"}, nil
		}
		wait := automationWait{State: "playing", timeout: time.Second}
		if err := wait.execute(t.Context(), nil); err != nil || time.Since(start) >= time.Second {
			t.Fatalf("after %v: %v", time.Since(start), err)
		}
	})
}
