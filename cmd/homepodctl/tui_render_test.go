package main

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agisilaos/homepodctl/internal/music"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func checkCanvas(t *testing.T, m tuiModel) string {
	t.Helper()
	view := m.View()
	lines := strings.Split(view, "\n")
	if len(lines) != m.height {
		t.Fatalf("height %d, want %d", len(lines), m.height)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w != m.width {
			t.Fatalf("row %d width=%d want %d: %q", i, w, m.width, line)
		}
		if m.opts.noColor && strings.ContainsAny(line, "\r\n\t\x1b\a") {
			t.Fatalf("control in row %d: %q", i, line)
		}
	}
	return view
}

func TestDashboardMetadata(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.width = 120
	now := &m.snapshot.NowPlaying
	now.Track.Name = "Night\nSong"
	now.Track.Artist = "Band\tTwo"
	now.Track.Album = "Album\rOne"
	now.PlaylistName = "Quiet\u2028Mix"
	before := now.Track
	view := checkCanvas(t, m)
	for _, label := range []string{"Night Song", "Band Two", "Album One", "Quiet Mix"} {
		if !strings.Contains(view, label) {
			t.Errorf("missing %q", label)
		}
	}
	if now.Track != before {
		t.Fatal("display changed source metadata")
	}
}

func TestDashboardRoomText(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.width = 100
	d := &m.snapshot.Devices[0]
	d.Name = "Room\nB"
	d.Kind = "Apple\tTV"
	m.togglePendingRoom()
	view := checkCanvas(t, m)
	if !strings.Contains(view, "Apple TV") || !strings.Contains(view, "+ Room B") || d.Name != "Room\nB" {
		t.Fatal(view)
	}
}

func TestDashboardDiagnostics(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.opts.verbose = true
	m.width = 160
	m.lastAction = "Set Room\nB volume"
	m.notice = "\x1b[31mfailed\x1b[0m\rcheck Music\a"
	view := checkCanvas(t, m)
	if !strings.Contains(view, "failed check Music") || !strings.Contains(view, "Set Room B volume") {
		t.Fatal(view)
	}
	m.snapshot = nil
	m.lastError = "detail\nretry"
	if !strings.Contains(checkCanvas(t, m), "detail retry") {
		t.Error("backend detail lost")
	}
}

func TestClipGraphemeCells(t *testing.T) {
	for _, tc := range []struct {
		label string
		width int
		want  string
	}{
		{"e\u0301cole", 2, "e\u0301…"}, {"👨‍👩‍👧‍👦 room", 3, "👨‍👩‍👧‍👦…"}, {"東京の家", 5, "東京…"}, {"📺", 1, "…"}, {"ok", 0, ""},
	} {
		if got := clipRunes(tc.label, tc.width); got != tc.want {
			t.Errorf("%q at %d: %q want %q", tc.label, tc.width, got, tc.want)
		}
	}
}

func TestDashboardColumns(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	d := music.AirPlayDevice{Name: "Living room with a long name", Available: true, Volume: 100, Selected: true}
	for _, width := range []int{44, 45, 63, 64, 92} {
		header, row := m.renderRoomHeader(width), m.renderRoom(d, width)
		if lipgloss.Width(header) != width || lipgloss.Width(row) != width || !strings.HasSuffix(row, "100%") || !strings.Contains(row, "● ON") || !strings.Contains(row, "○ IDLE") {
			t.Errorf("width %d %q %q", width, header, row)
		}
		if width == 44 && !strings.Contains(row, "…") {
			t.Error("clipped name needs an ellipsis")
		}
	}
}

func TestDashboardCompactHelp(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.width, m.height = 48, 14
	m.showHelp, m.opts.nativeDefault, m.opts.verbose = true, true, true
	m.lastAction = strings.Repeat("Room", 13)
	view := checkCanvas(t, m)
	footer := strings.Split(view, "\n")[13]
	if !strings.Contains(footer, "connected") || !strings.Contains(footer, "? help") || !strings.Contains(footer, "q quit") {
		t.Error(footer)
	}
	if !strings.Contains(view, "NATIVE DEFAULT") || !strings.Contains(view, "AirPlay only") || !strings.Contains(view, "close help") {
		t.Fatal(view)
	}
}

func TestDashboardCompactFooter(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.lastUpdated = time.Now()
	if text := m.renderStatus(48); strings.Contains(text, "…") || !strings.Contains(text, "connected") {
		t.Error(text)
	}
	m.snapshot = nil
	if text := m.renderStatus(48); !strings.Contains(text, "retrying") || !strings.Contains(text, "q quit") {
		t.Error(text)
	}
}

func TestDashboardCompactTimings(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.opts.verbose = true
	m.lastTiming = 127 * time.Millisecond
	for _, action := range []string{"Refresh", "Set Living Room volume"} {
		m.lastAction = action
		text := m.renderStatus(48)
		for _, want := range []string{"connected", strings.Fields(action)[0], "127ms", "? help", "q quit"} {
			if !strings.Contains(text, want) {
				t.Errorf("missing %s in %q", want, text)
			}
		}
	}
}

func TestDashboardResizedBackgrounds(t *testing.T) {
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(profile) })
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.opts.noColor = false
	for _, height := range []int{2, 6} {
		rows := strings.Split(m.renderCanvas([]string{"Title", "Body", "Footer"}, 20, height), "\n")
		for i, line := range rows {
			isEdge := i == 0 || i == height-1
			if strings.Contains(line, "48;2;9;11;16m") != isEdge {
				t.Errorf("wrong canvas background on row %d of %d: %q", i, height, line)
			}
		}
	}
}

func TestDashboardConnectionStates(t *testing.T) {
	m := newTUIModel(t.Context(), &fakeTUIPlaybackService{}, tuiOptions{noColor: true, refresh: time.Second})
	if v := checkCanvas(t, m); !strings.Contains(v, "CONNECTING") || strings.Contains(v, "disconnected") {
		t.Error("initial read looks disconnected")
	}
	updated, _ := m.Update(tuiSnapshotMsg{err: errors.New("offline")})
	m = updated.(tuiModel)
	if v := checkCanvas(t, m); !strings.Contains(v, "DISCONNECTED") || !strings.Contains(v, "retrying") {
		t.Error("missing retry")
	}
	updated, _ = m.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: time.Now()})
	if v := checkCanvas(t, updated.(tuiModel)); !strings.Contains(v, "AIRPLAY · LIVE") || strings.Contains(v, "offline") {
		t.Error("missing recovery")
	}
}

func TestDashboardPlaybackLabels(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	for state, label := range map[string]string{"playing": "▶ PLAYING", "paused": "Ⅱ PAUSED", "stopped": "■ STOPPED", "": "UNKNOWN"} {
		m.snapshot.NowPlaying.PlayerState = state
		m.snapshot.NowPlaying.Track.Name = ""
		view := checkCanvas(t, m)
		if !strings.Contains(view, label) || state != "playing" && strings.Contains(view, "▶") {
			t.Errorf("incorrect state for %q", state)
		}
		if state == "playing" && !strings.Contains(view, "Untitled") {
			t.Error("untitled stream treated as stopped")
		}
	}
}

func TestDashboardPendingSummary(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.width = 110
	m.pendingEdit = true
	m.pending = map[string]bool{"id:B1": true}
	view := checkCanvas(t, m)
	if strings.Contains(view, "1 OUTPUTS") {
		t.Error("wrong singular label")
	}
	for _, s := range []string{"CURRENT ROUTE · 1 OUTPUT", "+ Bedroom", "− Living Room", "ENTER TO APPLY"} {
		if !strings.Contains(view, s) {
			t.Error(s)
		}
	}
	m.width = 48
	m.snapshot.Devices[0].Name = strings.Repeat("long", 18)
	if line := m.renderPending(44); !strings.Contains(line, "(2)") || !strings.Contains(line, "…") {
		t.Errorf("missing change count: %q", line)
	}
	m.pending = nil
	if line := m.renderPending(44); strings.Contains(line, "ENTER TO APPLY") || !strings.Contains(line, "ADD A ROOM") {
		t.Error(line)
	}
}

func TestDashboardConfirming(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.pendingEdit = true
	m.confirmation = &tuiConfirmation{kind: tuiConfirmRoute}
	got, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = got.(tuiModel)
	view := checkCanvas(t, m)
	if cmd != nil || !strings.Contains(view, "CONFIRMING") || strings.Contains(view, "ENTER TO APPLY") || !strings.Contains(m.notice, "confirm") {
		t.Fatal(view)
	}
	m.stale = true
	if !strings.Contains(m.renderTitle(80), "STALE") {
		t.Fatal("confirmation obscured stale state")
	}
}

func TestDashboardBlockedKeyAfterRecovery(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	failed, _ := m.Update(tuiSnapshotMsg{err: errors.New("offline")})
	recovered, _ := failed.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: time.Now()})
	refreshing, _ := tuiKey(recovered.(tuiModel), 'r')
	blocked, cmd := tuiKey(refreshing, 's')
	if cmd != nil || !strings.Contains(blocked.notice, "refresh") {
		t.Fatalf("missing blocked-key notice after recovery: %q", blocked.notice)
	}
}

func TestDashboardRefreshNotices(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.refreshing = true
	blocked, cmd := tuiKey(m, 's')
	if cmd != nil || !strings.Contains(blocked.notice, "refresh") {
		t.Fatal(blocked.notice)
	}
	updated, _ := blocked.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: time.Now()})
	if got := updated.(tuiModel).notice; got != "" {
		t.Errorf("notice after refresh = %q", got)
	}
	m.setNotice("Action failed", tuiNoticeError)
	if next, _ := tuiKey(m, 's'); next.notice != "Action failed" {
		t.Error("blocked key hid action failure")
	}
}

func TestDashboardProgress(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	for _, tc := range []struct {
		pos, duration float64
		filled        int
	}{
		{-2, 20, 0}, {25, 20, 12}, {2, 0, 0}, {math.NaN(), 3, 0}, {5, math.Inf(1), 0},
	} {
		now := music.NowPlaying{PlayerPositionS: tc.pos, Track: music.NowPlayingTrack{DurationS: tc.duration}}
		bar := m.renderProgress(now, 24)
		if strings.Count(bar, "━") != tc.filled || strings.Contains(bar, "-") {
			t.Error(bar)
		}
	}
	for _, n := range []float64{math.Inf(1), math.NaN(), math.MaxFloat64} {
		if got := formatClock(n); got != "0:00" {
			t.Error(got)
		}
	}
}

func TestDashboardCanvasOwnsRows(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	input := []string{"header", "body", "footer"}
	original := slices.Clone(input)
	for _, h := range []int{6, 3, 2, 1} {
		lines := strings.Split(m.renderCanvas(input, 12, h), "\n")
		if !slices.Equal(input, original) || len(lines) != h || strings.TrimSpace(lines[h-1]) != "footer" {
			t.Fatal(h, input, lines)
		}
	}
}

func TestDashboardRoomWindow(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.snapshot.Devices = nil
	for _, name := range []string{"A", "B", "C", "D", "E", "F", "G"} {
		m.snapshot.Devices = append(m.snapshot.Devices, music.AirPlayDevice{Name: "Room " + name, PersistentID: name})
	}
	for focus, want := range map[string]string{"A": "1–3/7", "D": "3–5/7", "G": "5–7/7"} {
		m.focusKey = "id:" + focus
		lines := m.renderRooms(80, 5)
		if len(lines) != 5 || !strings.Contains(lines[0], want) || !strings.Contains(strings.Join(lines, "\n"), "▌› Room "+focus) {
			t.Error(lines)
		}
	}
}
