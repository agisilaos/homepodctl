package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

func TestAirPlayConfirmation(t *testing.T) {
	match := music.NowPlaying{PlayerState: "playing", PlaylistID: "a", Outputs: []music.AirPlayDevice{{Name: "Office"}, {Name: "Kitchen"}}}
	for _, tc := range []struct {
		name    string
		first   music.NowPlaying
		err     error
		delayed bool
		reads   int
		reason  string
	}{
		{"matched", match, nil, false, 1, ""},
		{"transition", music.NowPlaying{PlayerState: "paused"}, nil, true, 2, ""},
		{"partial transition", music.NowPlaying{PlayerState: "paused"}, errors.New("device failure"), true, 2, ""},
		{"paused", music.NowPlaying{PlayerState: "paused"}, nil, false, 2, "playing"},
		{"wrong ID", music.NowPlaying{PlayerState: "playing", PlaylistID: "B"}, nil, false, 2, "playlist"},
		{"missing ID", music.NowPlaying{PlayerState: "playing"}, nil, false, 2, "playlist"},
		{"missing room", music.NowPlaying{PlayerState: "playing", PlaylistID: "A", Outputs: match.Outputs[:1]}, nil, false, 2, "outputs"},
		{"extra room", music.NowPlaying{PlayerState: "playing", PlaylistID: "A", Outputs: append(slices.Clone(match.Outputs), music.AirPlayDevice{Name: "Hall"})}, nil, false, 2, "outputs"},
		{"discovery failure", music.NowPlaying{PlayerState: "playing", PlaylistID: "A"}, errors.New("discovery failed"), false, 2, "outputs"},
		{"unavailable", music.NowPlaying{}, errors.New("unavailable"), false, 1, "Music"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := recordPlayBackend(t)
			synctest.Test(t, func(t *testing.T) {
				reads := 0
				start := time.Now()
				playbackApp.snapshotFn = func(ctx context.Context) (music.PlaybackSnapshot, error) {
					reads++
					if deadline, ok := ctx.Deadline(); !ok || deadline.Sub(start) != 2*time.Second {
						t.Fatalf("deadline: %v", deadline)
					}
					if reads == 2 && tc.delayed {
						return music.PlaybackSnapshot{NowPlaying: match}, nil
					}
					return music.PlaybackSnapshot{NowPlaying: tc.first}, tc.err
				}
				cfg := &native.Config{Defaults: native.DefaultsConfig{Backend: "airplay", Rooms: []string{" kitchen ", "Office", "Office"}}}
				var stdout string
				stderr := captureStderr(t, func() {
					stdout = captureStdout(t, func() { cmdPlay(t.Context(), cfg, []string{"--playlist-id", "A", "--json"}) })
				})
				var got actionResult
				if err := json.Unmarshal([]byte(stdout), &got); err != nil || !got.OK || stderr != "" {
					t.Fatalf("stdout=%s stderr=%q err=%v", stdout, stderr, err)
				}
				if tc.reason == "" {
					if got.Confirmation != "confirmed" || got.ConfirmationReason != "" || got.NowPlaying == nil || got.NowPlaying.PlaylistID != match.PlaylistID {
						t.Errorf("want confirmed with matching read: %s", stdout)
					}
				} else if got.Confirmation != "unconfirmed" || !strings.Contains(got.ConfirmationReason, tc.reason) {
					t.Errorf("want unconfirmed (%s): %s", tc.reason, stdout)
				}
				want := []string{"lookup:A", "outputs: kitchen ,Office,Office", "shuffle:false", "play:A"}
				if reads != tc.reads || !slices.Equal(r.calls, want) || (reads == 2 && time.Since(start) <= 0) {
					t.Errorf("reads=%d calls=%v elapsed=%s", reads, r.calls, time.Since(start))
				}
			})
		})
	}
}

func TestPlayObservationTimeoutPreservesAcceptance(t *testing.T) {
	recordPlayBackend(t)
	synctest.Test(t, func(t *testing.T) {
		playbackApp.snapshotFn = func(ctx context.Context) (music.PlaybackSnapshot, error) {
			<-ctx.Done()
			return music.PlaybackSnapshot{}, ctx.Err()
		}
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		start := time.Now()
		out := captureStdout(t, func() {
			cmdPlay(ctx, &native.Config{}, []string{"--backend", "airplay", "--playlist-id", "A", "--room", "Kitchen", "--json"})
		})
		if !strings.Contains(out, `"ok": true`) || !strings.Contains(out, `"confirmation": "unconfirmed"`) || !strings.Contains(out, "timed out") || time.Since(start) != 50*time.Millisecond {
			t.Fatal(out)
		}
	})
}

func TestAirPlayFeedbackStreams(t *testing.T) {
	recordPlayBackend(t)
	previous := quiet
	t.Cleanup(func() { quiet = previous })
	cfg := &native.Config{Defaults: native.DefaultsConfig{Backend: "airplay"}}
	out := captureStdout(t, func() { cmdPlay(t.Context(), cfg, []string{"Focus"}) })
	if !strings.Contains(out, "confirmed playlist playback") || strings.Contains(out, "selected outputs") {
		t.Fatalf("no room target: %q", out)
	}
	playbackApp.snapshotFn = func(context.Context) (music.PlaybackSnapshot, error) {
		return music.PlaybackSnapshot{NowPlaying: music.NowPlaying{PlayerState: "playing", PlaylistID: "A"}}, errors.New("device failure")
	}
	for _, tc := range []struct {
		quiet, plain bool
		stdout       string
	}{
		{false, false, "state=playing pos=0:00 shuffle=off repeat=\n"},
		{false, true, "playing\t\t\t\t\t\n"},
		{true, false, ""},
	} {
		quiet = tc.quiet
		args := []string{"Focus", "--room", "Kitchen"}
		if tc.plain {
			args = append(args, "--plain")
		}
		var stderr string
		synctest.Test(t, func(t *testing.T) {
			stderr = captureStderr(t, func() { out = captureStdout(t, func() { cmdPlay(t.Context(), cfg, args) }) })
		})
		if out != tc.stdout || !strings.Contains(stderr, "accepted but unconfirmed") || !strings.Contains(stderr, "homepodctl status") {
			t.Errorf("stdout=%q stderr=%q", out, stderr)
		}
	}
}

func TestPlayWithoutRoomTargetOnlyConfirmsPlaylist(t *testing.T) {
	recordPlayBackend(t)
	synctest.Test(t, func(t *testing.T) {
		reads := 0
		playbackApp.playerFn = func(context.Context) (music.NowPlaying, error) {
			reads++
			if reads == 1 {
				return music.NowPlaying{PlayerState: "paused"}, nil
			}
			return music.NowPlaying{PlayerState: "playing", PlaylistID: "A"}, nil
		}
		playbackApp.snapshotFn = func(context.Context) (music.PlaybackSnapshot, error) {
			return music.PlaybackSnapshot{NowPlaying: music.NowPlaying{PlayerState: "playing", PlaylistID: "A"}}, errors.New("device failure")
		}
		out, err := runPlayJSON(t, &native.Config{}, []string{"Focus", "--backend", "airplay"}, false)
		if err != nil || reads != 2 || out.Confirmation != "confirmed" || len(out.Rooms) != 0 || out.NowPlaying == nil || out.NowPlaying.Outputs != nil {
			t.Fatalf("result=%+v err=%v", out, err)
		}
	})
}

func TestRoomlessPlaybackSkipsDeviceDiscovery(t *testing.T) {
	recordPlayBackend(t)
	synctest.Test(t, func(t *testing.T) {
		playbackApp.snapshotFn = func(ctx context.Context) (music.PlaybackSnapshot, error) {
			<-ctx.Done()
			return music.PlaybackSnapshot{NowPlaying: music.NowPlaying{PlayerState: "playing", PlaylistID: "A"}}, ctx.Err()
		}
		start := time.Now()
		out, err := runPlayJSON(t, &native.Config{}, []string{"Focus", "--backend", "airplay"}, false)
		if err != nil || out.Confirmation != "confirmed" || time.Since(start) >= 2*time.Second {
			t.Fatalf("after %v: result=%+v err=%v", time.Since(start), out, err)
		}
	})
}

func TestSelectedRoomsUseUnicodeCaseFolding(t *testing.T) {
	if !sameSelectedRooms([]string{"ΧΩΡΟΣ", "χωροσ"}, []music.AirPlayDevice{{Name: "χωρος"}}) {
		t.Fatal("room matching must handle both forms of sigma")
	}
}
