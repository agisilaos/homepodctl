package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

func isolateDoctor(t *testing.T) {
	t.Helper()
	oldLook, oldPath, oldLoad, oldRead := lookPath, configPath, loadConfigOptional, playbackApp.nowPlayingFn
	t.Cleanup(func() {
		lookPath, configPath, loadConfigOptional, playbackApp.nowPlayingFn = oldLook, oldPath, oldLoad, oldRead
	})
	lookPath = func(name string) (string, error) { return name, nil }
	configPath = func() (string, error) { return "/fixture/config.json", nil }
	loadConfigOptional = func() (*native.Config, error) { return &native.Config{}, nil }
	playbackApp.nowPlayingFn = func(context.Context) (music.NowPlaying, error) { return music.NowPlaying{}, nil }
}

func findDoctorCheck(t *testing.T, report doctorReport, name string) doctorCheck {
	t.Helper()
	for _, c := range report.Checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %s check in %+v", name, report)
	return doctorCheck{}
}

func TestDoctorInvalidSettings(t *testing.T) {
	isolateDoctor(t)
	for _, tc := range []struct {
		cfg                  *native.Config
		err                  error
		status, message, tip string
		ok                   bool
	}{
		{&native.Config{Defaults: native.DefaultsConfig{Volume: intPtr(101)}}, nil, "warn", "1 issue", "config validate", true},
		{&native.Config{Aliases: map[string]native.Alias{"private": {Backend: "bad"}}, Native: native.NativeConfig{Playlists: map[string]map[string]string{"private": {"Jazz": ""}}}}, nil, "warn", "2 issues", "config validate", true},
		{nil, errors.New("bad JSON"), "fail", "bad JSON", "backup", false},
	} {
		loadConfigOptional = func() (*native.Config, error) { return tc.cfg, tc.err }
		report := runDoctorChecks(t.Context())
		c := findDoctorCheck(t, report, "config")
		if report.OK != tc.ok || c.Status != tc.status || !strings.Contains(c.Message, tc.message) || !strings.Contains(c.Tip, tc.tip) || strings.Contains(c.Message+c.Tip, "private") {
			t.Errorf("want %s %s, got %+v", tc.status, tc.message, report)
		}
	}
}

func TestDoctorMissingConfigPath(t *testing.T) {
	isolateDoctor(t)
	configPath = func() (string, error) { return "", errors.New("no path") }
	loadConfigOptional = func() (*native.Config, error) { t.Fatal("unexpected config read"); return nil, nil }
	report := runDoctorChecks(t.Context())
	c := findDoctorCheck(t, report, "config-path")
	if report.OK || c.Status != "fail" || !strings.Contains(c.Tip, "HOME") || findDoctorCheck(t, report, "music-backend").Status != "pass" {
		t.Errorf("unexpected checks: %+v", report)
	}
}

func TestDoctorMusicGuidance(t *testing.T) {
	isolateDoctor(t)
	for _, tc := range []struct {
		cause error
		want  string
	}{
		{&music.ScriptError{Err: errors.New("exit"), Output: "Not authorised to send Apple events"}, "System Settings"},
		{&music.ScriptError{Err: errors.New("exit"), Output: "Connection invalid"}, "Open Music"},
		{&music.ScriptError{Err: errors.New("exit"), Output: "AppleEvent timed out (-1712)"}, "responding"},
		{context.DeadlineExceeded, "responding"},
		{context.Canceled, "canceled"},
	} {
		playbackApp.nowPlayingFn = func(context.Context) (music.NowPlaying, error) {
			return music.NowPlaying{}, fmt.Errorf("read: %w", tc.cause)
		}
		report := runDoctorChecks(t.Context())
		c := findDoctorCheck(t, report, "music-backend")
		if !report.OK || c.Status != "warn" || !strings.Contains(c.Tip, tc.want) || tc.cause == context.Canceled && strings.Contains(c.Tip, "permission") {
			t.Errorf("cause %v: %+v", tc.cause, c)
		}
	}
}

func TestDoctorProbeLifetime(t *testing.T) {
	isolateDoctor(t)
	synctest.Test(t, func(t *testing.T) {
		for _, limit := range []time.Duration{time.Second, time.Minute} {
			parent, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			var read context.Context
			playbackApp.nowPlayingFn = func(ctx context.Context) (music.NowPlaying, error) { read = ctx; return music.NowPlaying{}, nil }
			runDoctorChecks(parent)
			if read == nil {
				t.Fatal("missing probe")
			}
			deadline, ok := read.Deadline()
			if !ok || read.Err() != context.Canceled || parent.Err() != nil {
				t.Fatal("probe did not release its own bounded context")
			}
			if got := time.Until(deadline); got != min(limit, 5*time.Second) {
				t.Errorf("probe deadline %v with parent limit %v", got, limit)
			}
		}
	})
}

func TestDoctorSetupSkipsSavedValueWarnings(t *testing.T) {
	isolateDoctor(t)
	loadConfigOptional = func() (*native.Config, error) {
		return &native.Config{Defaults: native.DefaultsConfig{Backend: "old"}}, nil
	}
	if check := findDoctorCheck(t, collectDoctorReport(t.Context(), false), "config"); check.Status != "pass" {
		t.Errorf("unexpected warning for pre-save settings: %+v", check)
	}
}

func TestDoctorMissingTools(t *testing.T) {
	isolateDoctor(t)
	lookPath = func(string) (string, error) { return "", errors.New("missing") }
	report := runDoctorChecks(t.Context())
	for name, status := range map[string]string{"osascript": "fail", "shortcuts": "warn"} {
		c := findDoctorCheck(t, report, name)
		if c.Status != status || !strings.Contains(c.Tip, "command -v "+name) || !strings.Contains(c.Tip, "PATH") {
			t.Errorf("missing tool: %+v", c)
		}
	}
}
