package main

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/agisilaos/homepodctl/internal/music"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

type fakeTUIPlaybackService struct {
	snapshot    music.PlaybackSnapshot
	snapshotErr error
	bounded     bool
	actions     []string
	route       []string
	volumeRoom  string
	volume      int
	actionErr   error
}

func (f *fakeTUIPlaybackService) Snapshot(ctx context.Context) (music.PlaybackSnapshot, error) {
	_, f.bounded = ctx.Deadline()
	return f.snapshot, f.snapshotErr
}

func (f *fakeTUIPlaybackService) SetRoute(_ context.Context, rooms []string) error {
	f.actions = append(f.actions, "route")
	f.route = append([]string(nil), rooms...)
	return f.actionErr
}

func (f *fakeTUIPlaybackService) SetVolume(_ context.Context, room string, value int) error {
	f.actions = append(f.actions, "volume")
	f.volumeRoom, f.volume = room, value
	return f.actionErr
}

func (f *fakeTUIPlaybackService) PlayPause(context.Context) error {
	f.actions = append(f.actions, "playpause")
	return f.actionErr
}

func (f *fakeTUIPlaybackService) Stop(context.Context) error {
	f.actions = append(f.actions, "stop")
	return f.actionErr
}

func (f *fakeTUIPlaybackService) Next(context.Context) error {
	f.actions = append(f.actions, "next")
	return f.actionErr
}

func (f *fakeTUIPlaybackService) Previous(context.Context) error {
	f.actions = append(f.actions, "previous")
	return f.actionErr
}

func sampleTUISnapshot() music.PlaybackSnapshot {
	bedroom := music.AirPlayDevice{Name: "Bedroom", Kind: "HomePod mini", Available: true, Volume: 25, PersistentID: "B1"}
	living := music.AirPlayDevice{Name: "Living Room", Kind: "HomePod mini", Available: true, Selected: true, Active: true, Volume: 42, PersistentID: "L1"}
	return music.PlaybackSnapshot{
		NowPlaying: music.NowPlaying{
			PlayerState:     "playing",
			PlayerPositionS: 138,
			ShuffleEnabled:  true,
			SongRepeat:      "all",
			PlaylistName:    "Chill Mix",
			Track: music.NowPlayingTrack{
				Name:      "Chihiro",
				Artist:    "Billie Eilish",
				Album:     "HIT ME HARD AND SOFT",
				DurationS: 303,
			},
			Outputs: []music.AirPlayDevice{living},
		},
		Devices: []music.AirPlayDevice{living, bedroom},
	}
}

func readyTUIModel(service *fakeTUIPlaybackService) tuiModel {
	m := newTUIModel(context.Background(), service, tuiOptions{
		refresh:       time.Second,
		actionTimeout: time.Second,
		noColor:       true,
	})
	updated, _ := m.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: time.Now(), duration: time.Millisecond})
	return updated.(tuiModel)
}

func TestTUIModelSnapshotSortsRoomsAndPreservesFocus(t *testing.T) {
	service := &fakeTUIPlaybackService{}
	m := readyTUIModel(service)
	if got := m.snapshot.Devices[0].Name; got != "Bedroom" {
		t.Fatalf("first Room=%q, want Bedroom", got)
	}
	if m.focusKey != "id:B1" {
		t.Fatalf("focus=%q, want Bedroom persistent ID", m.focusKey)
	}

	m.focusKey = "id:L1"
	snapshot := sampleTUISnapshot()
	snapshot.Devices = append([]music.AirPlayDevice(nil), snapshot.Devices...)
	updated, _ := m.Update(tuiSnapshotMsg{snapshot: snapshot, at: time.Now()})
	m = updated.(tuiModel)
	if m.focusKey != "id:L1" {
		t.Fatalf("focus=%q, want Living Room preserved", m.focusKey)
	}
}

func TestTUIModelStagesRouteAndRejectsEmptyRoute(t *testing.T) {
	service := &fakeTUIPlaybackService{snapshot: sampleTUISnapshot()}
	m := readyTUIModel(service)
	m.focusKey = "id:L1"

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = updated.(tuiModel)
	if !m.pendingEdit || m.pending["id:L1"] {
		t.Fatalf("pending=%v edit=%t, want Living Room removed", m.pending, m.pendingEdit)
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(tuiModel)
	if cmd != nil || !strings.Contains(m.notice, "at least one Room") {
		t.Fatalf("cmd=%v notice=%q, want empty-route rejection", cmd, m.notice)
	}

	m.focusKey = "id:B1"
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = updated.(tuiModel)
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(tuiModel)
	if cmd == nil || !m.busy {
		t.Fatalf("expected route action, busy=%t", m.busy)
	}
	msg := cmd().(tuiActionMsg)
	if msg.err != nil || strings.Join(service.route, ",") != "Bedroom" {
		t.Fatalf("route=%v err=%v, want Bedroom", service.route, msg.err)
	}
	updated, _ = m.Update(msg)
	m = updated.(tuiModel)
	if m.confirmation == nil || !m.pendingEdit || !strings.Contains(m.notice, "confirming") {
		t.Fatalf("confirmation=%v edit=%t notice=%q, want pending confirmation", m.confirmation, m.pendingEdit, m.notice)
	}

	updated, _ = m.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: time.Now()})
	m = updated.(tuiModel)
	if m.confirmation == nil || !m.pendingEdit {
		t.Fatal("old route snapshot prematurely confirmed the change")
	}
	confirmed := sampleTUISnapshot()
	for index := range confirmed.Devices {
		confirmed.Devices[index].Selected = confirmed.Devices[index].Name == "Bedroom"
	}
	updated, _ = m.Update(tuiSnapshotMsg{snapshot: confirmed, at: time.Now()})
	m = updated.(tuiModel)
	if m.confirmation != nil || m.pendingEdit || !strings.Contains(m.notice, "completed") {
		t.Fatalf("confirmation=%v edit=%t notice=%q, want confirmed route", m.confirmation, m.pendingEdit, m.notice)
	}
}

func TestTUIModelPreflightsRouteAgainstExternalChanges(t *testing.T) {
	service := &fakeTUIPlaybackService{snapshot: sampleTUISnapshot()}
	m := readyTUIModel(service)

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = updated.(tuiModel)
	if !m.pendingEdit {
		t.Fatal("expected staged Bedroom addition")
	}
	for index := range service.snapshot.Devices {
		service.snapshot.Devices[index].Selected = service.snapshot.Devices[index].Name == "Bedroom"
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(tuiModel)
	message := cmd().(tuiActionMsg)
	if message.conflict == nil || len(service.route) != 0 {
		t.Fatalf("conflict=%v route=%v, want no route mutation", message.conflict, service.route)
	}
	updated, _ = m.Update(message)
	m = updated.(tuiModel)
	if m.pendingEdit || !strings.Contains(m.notice, "changed externally") || !m.pending["id:B1"] {
		t.Fatalf("pending=%v edit=%t notice=%q", m.pending, m.pendingEdit, m.notice)
	}
}

func TestTUIModelResetsPendingRouteAfterExternalChange(t *testing.T) {
	service := &fakeTUIPlaybackService{}
	m := readyTUIModel(service)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = updated.(tuiModel)
	if !m.pendingEdit {
		t.Fatal("expected pending route edit")
	}

	snapshot := sampleTUISnapshot()
	for index := range snapshot.Devices {
		snapshot.Devices[index].Selected = snapshot.Devices[index].Name == "Bedroom"
	}
	updated, _ = m.Update(tuiSnapshotMsg{snapshot: snapshot, at: time.Now()})
	m = updated.(tuiModel)
	if m.pendingEdit || !strings.Contains(m.notice, "changed externally") || !m.pending["id:B1"] {
		t.Fatalf("pending=%v edit=%t notice=%q", m.pending, m.pendingEdit, m.notice)
	}
}

func TestTUIModelStaleSnapshotDisablesMutations(t *testing.T) {
	service := &fakeTUIPlaybackService{}
	m := readyTUIModel(service)
	updated, _ := m.Update(tuiSnapshotMsg{err: errors.New("boom"), at: time.Now()})
	m = updated.(tuiModel)
	if !m.stale || m.snapshot == nil {
		t.Fatalf("stale=%t snapshot=%v, want retained stale snapshot", m.stale, m.snapshot)
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(tuiModel)
	if cmd != nil || len(service.actions) != 0 || !strings.Contains(m.notice, "unavailable") {
		t.Fatalf("cmd=%v actions=%v notice=%q", cmd, service.actions, m.notice)
	}
}

func TestTUIModelVolumeActionUsesFocusedRoomAndRefreshes(t *testing.T) {
	service := &fakeTUIPlaybackService{snapshot: sampleTUISnapshot()}
	m := readyTUIModel(service)
	m.focusKey = "id:L1"

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'+'}})
	m = updated.(tuiModel)
	if cmd == nil || !m.busy {
		t.Fatal("expected busy volume action")
	}
	message := cmd()
	if service.volumeRoom != "Living Room" || service.volume != 47 {
		t.Fatalf("volume target=%q value=%d", service.volumeRoom, service.volume)
	}
	updated, refreshCmd := m.Update(message)
	m = updated.(tuiModel)
	if refreshCmd == nil || !m.refreshing || m.busy {
		t.Fatalf("refreshing=%t busy=%t cmd=%v", m.refreshing, m.busy, refreshCmd)
	}
	if m.confirmation == nil || !strings.Contains(m.notice, "confirming") {
		t.Fatalf("confirmation=%v notice=%q", m.confirmation, m.notice)
	}
	updated, _ = m.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: time.Now()})
	m = updated.(tuiModel)
	updated, blockedCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = updated.(tuiModel)
	if blockedCmd != nil || !strings.Contains(m.notice, "unavailable") {
		t.Fatalf("cmd=%v notice=%q, want mutation blocked during confirmation", blockedCmd, m.notice)
	}

	confirmed := sampleTUISnapshot()
	for index := range confirmed.Devices {
		if confirmed.Devices[index].Name == "Living Room" {
			confirmed.Devices[index].Volume = 47
		}
	}
	updated, _ = m.Update(tuiSnapshotMsg{snapshot: confirmed, at: time.Now()})
	m = updated.(tuiModel)
	if m.confirmation != nil || !strings.Contains(m.notice, "completed") {
		t.Fatalf("confirmation=%v notice=%q, want confirmed volume", m.confirmation, m.notice)
	}
}

func TestTUIModelVolumeConfirmationExpiryPreservesPendingRoute(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = updated.(tuiModel)
	if !m.pendingEdit {
		t.Fatal("expected pending route edit")
	}
	deadline := time.Now()
	m.confirmation = &tuiConfirmation{
		kind:           tuiConfirmVolume,
		action:         "Set Bedroom volume",
		deviceKey:      "id:B1",
		expectedVolume: 30,
		deadline:       deadline,
	}

	updated, _ = m.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: deadline.Add(time.Millisecond)})
	m = updated.(tuiModel)
	if m.confirmation != nil || !m.pendingEdit || !strings.Contains(m.notice, "not confirmed") {
		t.Fatalf("confirmation=%v edit=%t notice=%q", m.confirmation, m.pendingEdit, m.notice)
	}
}

func TestTUIModelIgnoresSupersededRefreshTick(t *testing.T) {
	service := &fakeTUIPlaybackService{}
	m := readyTUIModel(service)
	oldGeneration := m.refreshGeneration

	updated, refreshCmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	m = updated.(tuiModel)
	if refreshCmd == nil {
		t.Fatal("manual refresh did not start")
	}
	updated, _ = m.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: time.Now()})
	m = updated.(tuiModel)
	updated, cmd := m.Update(tuiRefreshTickMsg{generation: oldGeneration})
	m = updated.(tuiModel)
	if cmd != nil || m.refreshing {
		t.Fatalf("superseded tick started refresh: cmd=%v refreshing=%t", cmd, m.refreshing)
	}
}

func TestTUIModelSchedulesTickForReturnedGeneration(t *testing.T) {
	m := newTUIModel(context.Background(), &fakeTUIPlaybackService{}, tuiOptions{
		refresh:       time.Millisecond,
		actionTimeout: time.Second,
		noColor:       true,
	})
	updated, tickCmd := m.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: time.Now()})
	m = updated.(tuiModel)
	if tickCmd == nil {
		t.Fatal("snapshot did not schedule next refresh")
	}
	tick := tickCmd().(tuiRefreshTickMsg)
	if tick.generation != m.refreshGeneration {
		t.Fatalf("tick generation=%d model generation=%d", tick.generation, m.refreshGeneration)
	}
}

func TestTUIModelClearsRefreshFailureNoticeAfterRecovery(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	updated, _ := m.Update(tuiSnapshotMsg{err: errors.New("boom"), at: time.Now()})
	m = updated.(tuiModel)
	if !strings.Contains(m.notice, "Refresh failed") {
		t.Fatalf("notice=%q, want refresh failure", m.notice)
	}

	updated, _ = m.Update(tuiSnapshotMsg{snapshot: sampleTUISnapshot(), at: time.Now()})
	m = updated.(tuiModel)
	if m.notice != "" || m.stale {
		t.Fatalf("notice=%q stale=%t, want clean recovery", m.notice, m.stale)
	}
}

func TestTUIModelDoesNotInventPlaylistForStoppedMusic(t *testing.T) {
	service := &fakeTUIPlaybackService{}
	m := readyTUIModel(service)
	m.snapshot.NowPlaying.PlayerState = "stopped"
	m.snapshot.NowPlaying.Track = music.NowPlayingTrack{}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	m = updated.(tuiModel)
	if cmd != nil || len(service.actions) != 0 || !strings.Contains(m.notice, "homepodctl play") {
		t.Fatalf("cmd=%v actions=%v notice=%q", cmd, service.actions, m.notice)
	}
}

func TestTUIViewNoColorAndMinimumSize(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.width, m.height = 88, 24
	view := m.View()
	for _, want := range []string{"Chihiro", "Living Room", "● ON", "● PLAYING", "space play/pause"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "\x1b[") {
		t.Fatalf("NO_COLOR view contains ANSI escapes: %q", view)
	}

	m.width, m.height = 40, 10
	view = m.View()
	if !strings.Contains(view, "needs at least 48×14") {
		t.Fatalf("minimum-size view=%q", view)
	}
}

func TestTUIViewKeepsRedundantStateLabelsWhenColorEnabled(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.opts.noColor = false
	m.width, m.height = 88, 24
	view := m.View()
	for _, label := range []string{"PLAYING", "ON", "LIVE"} {
		if !strings.Contains(view, label) {
			t.Fatalf("colored view missing text label %q", label)
		}
	}
}

func TestTUIViewMaintainsBackgroundAcrossStyledSpans(t *testing.T) {
	colorProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(colorProfile) })

	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.opts.noColor = false
	m.width, m.height = 142, 42

	view := m.View()
	line, column, ok := firstTUIVisibleCellWithoutBackground(view)
	if ok {
		t.Fatalf("visible cell at line %d column %d lost the dashboard background", line, column)
	}

	var panelLine, focusedLine string
	for _, renderedLine := range strings.Split(view, "\n") {
		switch {
		case strings.Contains(renderedLine, "NOW PLAYING"):
			panelLine = renderedLine
		case strings.Contains(renderedLine, "Bedroom"):
			focusedLine = renderedLine
		}
	}
	if !strings.Contains(panelLine, "48;2;24;29;39m") {
		t.Fatalf("now-playing surface is missing the agreed panel background: %q", panelLine)
	}
	if count := strings.Count(focusedLine, "48;2;32;43;59m"); count < 4 {
		t.Fatalf("focused Room background was not restored across nested styles: count=%d line=%q", count, focusedLine)
	}
}

func TestTUIViewUsesMidnightMusicComposition(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.width, m.height = 88, 24
	lines := strings.Split(m.View(), "\n")

	var nowPlayingLine, focusedRoomLine string
	for _, line := range lines {
		switch {
		case strings.Contains(line, "NOW PLAYING"):
			nowPlayingLine = line
		case strings.Contains(line, "Bedroom"):
			focusedRoomLine = line
		}
	}
	if !strings.HasPrefix(nowPlayingLine, "  ▌ ") {
		t.Fatalf("now-playing panel lacks the agreed inset/accent: %q", nowPlayingLine)
	}
	if !strings.HasPrefix(focusedRoomLine, "  ▌› ") {
		t.Fatalf("focused Room lacks the agreed inset focus rail: %q", focusedRoomLine)
	}
}

func firstTUIVisibleCellWithoutBackground(value string) (int, int, bool) {
	line, column := 1, 0
	backgroundSet := false
	for index := 0; index < len(value); {
		if value[index] == '\x1b' && index+1 < len(value) && value[index+1] == '[' {
			end := index + 2
			for end < len(value) && value[end] != 'm' {
				end++
			}
			if end == len(value) {
				return line, column + 1, true
			}
			params := strings.Split(value[index+2:end], ";")
			for parameter := 0; parameter < len(params); parameter++ {
				code, _ := strconv.Atoi(params[parameter])
				switch code {
				case 0, 49:
					backgroundSet = false
				case 48:
					if parameter+4 < len(params) && params[parameter+1] == "2" {
						backgroundSet = true
						parameter += 4
					} else if parameter+2 < len(params) && params[parameter+1] == "5" {
						backgroundSet = true
						parameter += 2
					}
				}
			}
			index = end + 1
			continue
		}

		r, size := utf8.DecodeRuneInString(value[index:])
		index += size
		switch r {
		case '\n':
			line, column = line+1, 0
			continue
		case '\r':
			column = 0
			continue
		}
		column++
		if !backgroundSet {
			return line, column, true
		}
	}
	return 0, 0, false
}

func TestTUIViewCompactLayoutShowsRequiredStateAndFocusedRoom(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	for index := 0; index < 5; index++ {
		m.snapshot.Devices = append(m.snapshot.Devices, music.AirPlayDevice{
			Name:         "Room " + string(rune('A'+index)),
			Kind:         "Speaker",
			Available:    true,
			Volume:       10 + index,
			PersistentID: "R" + string(rune('A'+index)),
		})
	}
	m.focusKey = "id:RE"
	m.width, m.height = 48, 14
	view := m.View()
	for _, want := range []string{"HIT ME", "Chill Mix", "SHUFFLE ON", "REPEAT ALL", "KIND", "AUDIO", "Room E", "IDLE", "14%"} {
		if !strings.Contains(view, want) {
			t.Fatalf("compact view missing %q:\n%s", want, view)
		}
	}
}

func TestTUIMutationsRejectAmbiguousOrReplacedRoom(t *testing.T) {
	for _, change := range []string{"duplicate", "replaced", "unavailable"} {
		for _, action := range []string{"volume", "route"} {
			t.Run(change+"/"+action, func(t *testing.T) {
				service := &fakeTUIPlaybackService{snapshot: sampleTUISnapshot()}
				m := readyTUIModel(service)
				m.focusKey = "id:L1"
				var cmd tea.Cmd
				if action == "volume" {
					_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'+'}})
				} else {
					cmd = m.routeActionCmd([]string{"Bedroom"}, selectedRouteSignature(m.snapshot.Devices), "id:B1")
				}
				// Change identity after rendering, before the mutation's fresh preflight.
				fresh := sampleTUISnapshot()
				index := 0
				if action == "route" {
					index = 1
				}
				switch change {
				case "duplicate":
					duplicate := fresh.Devices[index]
					duplicate.PersistentID = "DUPLICATE"
					duplicate.Selected = false
					fresh.Devices = append(fresh.Devices, duplicate)
				case "replaced":
					fresh.Devices[index].PersistentID = "REPLACEMENT"
				case "unavailable":
					fresh.Devices[index].Available = false
				}
				service.snapshot = fresh
				if cmd == nil {
					t.Fatal("missing action command")
				}
				msg := cmd().(tuiActionMsg)
				if msg.err == nil && msg.conflict == nil {
					t.Fatal("unsafe target accepted")
				}
				if len(service.actions) != 0 {
					t.Fatalf("mutated ambiguous/stale target: %v", service.actions)
				}
			})
		}
	}
}

func TestTUISnapshotCommandOwnsSortedDevices(t *testing.T) {
	service := &fakeTUIPlaybackService{snapshot: sampleTUISnapshot()}
	m := newTUIModel(t.Context(), service, tuiOptions{refresh: time.Second, actionTimeout: time.Second})
	msg := m.Init()().(tuiSnapshotMsg)
	if !service.bounded || msg.err != nil {
		t.Fatalf("bounded=%t, err=%v", service.bounded, msg.err)
	}
	next, _ := m.Update(msg)
	if next.(tuiModel).snapshot.Devices[0].Name != "Bedroom" || service.snapshot.Devices[0].Name != "Living Room" {
		t.Fatal("the model must sort its own copy of the snapshot")
	}
}

func tuiKey(m tuiModel, key rune) (tuiModel, tea.Cmd) {
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
	return next.(tuiModel), cmd
}

func TestTUINavigation(t *testing.T) {
	service := &fakeTUIPlaybackService{}
	m := readyTUIModel(service)
	m, _ = tuiKey(m, 'k')
	if m.focusKey != "id:L1" {
		t.Errorf("wrap up: %s", m.focusKey)
	}
	m, _ = tuiKey(m, 'j')
	if m.focusKey != "id:B1" {
		t.Errorf("wrap down: %s", m.focusKey)
	}
	for _, want := range []bool{true, false} {
		var cmd tea.Cmd
		m, cmd = tuiKey(m, '?')
		if m.showHelp != want || cmd != nil {
			t.Fatalf("help=%t", m.showHelp)
		}
	}
	next, _ := m.Update(tuiSnapshotMsg{})
	m, _ = tuiKey(next.(tuiModel), 'j')
	if m.focusKey != "" {
		t.Errorf("focus on empty list: %s", m.focusKey)
	}
	_, quit := tuiKey(m, 'q')
	if quit == nil {
		t.Fatal("no quit command")
	}
	if _, ok := quit().(tea.QuitMsg); !ok || len(service.actions) != 0 {
		t.Errorf("expected quit without actions, got %v", service.actions)
	}
}

func TestTUITransportInterlock(t *testing.T) {
	for key, action := range map[rune]string{' ': "playpause", 's': "stop", 'n': "next", 'b': "previous"} {
		t.Run(action, func(t *testing.T) {
			service := &fakeTUIPlaybackService{snapshot: sampleTUISnapshot()}
			m, cmd := tuiKey(readyTUIModel(service), key)
			if !m.busy || cmd == nil {
				t.Fatal("transport did not start")
			}
			if _, dup := tuiKey(m, key); dup != nil {
				t.Fatal("dispatched again while busy")
			}
			next, refresh := m.Update(cmd())
			if len(service.actions) != 1 || service.actions[0] != action || next.(tuiModel).busy || !next.(tuiModel).refreshing || refresh == nil {
				t.Fatalf("actions=%v, expected refresh after %s", service.actions, action)
			}
			if _, ok := refresh().(tuiSnapshotMsg); !ok {
				t.Fatal("missing snapshot")
			}
		})
	}
}

func TestTUIVolumeLimits(t *testing.T) {
	for _, tc := range []struct {
		from int
		key  rune
		want int
	}{{0, '-', 0}, {100, '+', 100}, {2, '-', 0}, {98, '=', 100}} {
		service := &fakeTUIPlaybackService{snapshot: sampleTUISnapshot()}
		m := readyTUIModel(service)
		m.snapshot.Devices[0].Volume = tc.from
		_, cmd := tuiKey(m, tc.key)
		if tc.from == tc.want {
			if cmd != nil {
				t.Errorf("redundant volume request at %d", tc.from)
			}
			continue
		}
		if cmd == nil {
			t.Fatal("missing volume request")
		}
		if msg := cmd().(tuiActionMsg); msg.err != nil || service.volumeRoom != "Bedroom" || service.volume != tc.want {
			t.Fatalf("from %d: %+v, %v", tc.from, service, msg.err)
		}
	}
}

func TestTUIRouteEditingGuards(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.snapshot.Devices[0].Available = false
	for _, key := range []rune{'x', '+'} {
		next, cmd := tuiKey(m, key)
		if cmd != nil || next.pendingEdit || !strings.Contains(next.notice, "unavailable") {
			t.Fatalf("unavailable room accepted %c", key)
		}
	}
	m.snapshot.Devices[0].Available = true
	m, _ = tuiKey(m, 'x')
	if !m.pendingEdit {
		t.Fatal("missing pending edit")
	}
	m, _ = tuiKey(m, 'x')
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || m.pendingEdit || m.pendingBase != "" {
		t.Fatal("reverting a route left pending changes")
	}
}

func TestTUIRefreshCoalescing(t *testing.T) {
	m := readyTUIModel(&fakeTUIPlaybackService{})
	m.busy = true
	if _, cmd := tuiKey(m, 'r'); cmd != nil {
		t.Fatal("refresh during action")
	}
	m.busy = false
	next, cmd := tuiKey(m, 'r')
	if cmd == nil || !next.refreshing {
		t.Fatal("manual refresh did not start")
	}
	if again, dup := tuiKey(next, 'r'); dup != nil || again.refreshGeneration != next.refreshGeneration {
		t.Fatal("duplicate refresh")
	}
}
