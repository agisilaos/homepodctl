package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/native"
)

func snapshotFixture() *native.Config {
	return &native.Config{
		Defaults: native.DefaultsConfig{Backend: "native", Rooms: []string{"A", "B", "A"}},
		Native: native.NativeConfig{
			Playlists:       map[string]map[string]string{"A": {"First": "one", "30": "play A"}, "B": {"30": "play B"}, "Unused": {"First": "skip"}},
			VolumeShortcuts: map[string]map[string]string{"A": {"30": "level A"}, "B": {"30": "level B"}, "C": {"30": "level C"}, "Unused": {"30": "skip"}},
		},
	}
}

func TestAutomationSnapshotScope(t *testing.T) {
	play := automationStep{Type: "play", PlaylistID: "P"}
	volume := automationStep{Type: "volume.set", Value: intPtr(30), Rooms: automationRooms{"C", "Missing"}}
	for _, tc := range []struct {
		name, saved, backend string
		steps                []automationStep
		playlists, volumes   []string
	}{
		{"airplay override", "native", "airplay", []automationStep{play, volume}, nil, nil},
		{"music only", "native", "", []automationStep{{Type: "wait", State: "paused", Timeout: "1s"}, {Type: "transport", Action: "stop"}}, nil, nil},
		{"native override", "airplay", "native", []automationStep{play, play}, []string{"A", "B"}, nil},
		{"volume", "native", "", []automationStep{volume}, nil, []string{"C"}},
		{"mixed", "native", "", []automationStep{play, volume, {Type: "volume.set", Value: intPtr(30)}}, []string{"A", "B"}, []string{"A", "B", "C"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := snapshotFixture()
			cfg.Defaults.Backend = tc.saved
			doc := &automationFile{Name: "scope", Version: "1", Defaults: automationDefaults{Backend: tc.backend}, Steps: tc.steps}
			plan := mustCompileAutomation(t, cfg, doc)
			saved := plan.nativeConfig.Native
			if keys := sortedKeys(saved.Playlists); !slices.Equal(keys, tc.playlists) {
				t.Errorf("playlist rooms %q, want %q", keys, tc.playlists)
			}
			if keys := sortedKeys(saved.VolumeShortcuts); !slices.Equal(keys, tc.volumes) {
				t.Errorf("volume rooms %q, want %q", keys, tc.volumes)
			}
			before, err := json.Marshal(automationResultFromPlan("plan", plan))
			if err != nil {
				t.Fatal(err)
			}
			delete(cfg.Native.Playlists, "Unused")
			cfg.Native.VolumeShortcuts["Unused"]["30"] = "changed"
			after, err := json.Marshal(automationResultFromPlan("plan", mustCompileAutomation(t, cfg, doc)))
			if err != nil || string(before) != string(after) {
				t.Fatalf("unrelated config affected plan: %s vs %s (%v)", before, after, err)
			}
		})
	}
}

func TestAutomationSnapshotRoomSequence(t *testing.T) {
	oldShortcut, oldLookup := runNativeShortcut, findPlaylistNameByID
	t.Cleanup(func() { runNativeShortcut, findPlaylistNameByID = oldShortcut, oldLookup })
	var calls []string
	runNativeShortcut = func(_ context.Context, s string) error { calls = append(calls, s); return nil }
	findPlaylistNameByID = func(_ context.Context, id string) (string, error) { calls = append(calls, id); return "30", nil }
	cfg := snapshotFixture()
	plan := mustCompileAutomation(t, cfg, &automationFile{Version: "1", Name: "sequence", Steps: []automationStep{
		{Type: "play", Query: "30"}, {Type: "play", PlaylistID: "P"},
		{Type: "volume.set", Value: intPtr(30)}, {Type: "volume.set", Rooms: automationRooms{"C"}, Value: intPtr(30)},
		{Type: "volume.set", Rooms: automationRooms{"A", "Missing"}, Value: intPtr(30)},
	}})
	if len(calls) != 0 {
		t.Fatal(calls)
	}
	cfg.Native.Playlists["A"]["30"] = "changed"
	delete(cfg.Native.Playlists, "B")
	cfg.Native.VolumeShortcuts["Missing"] = map[string]string{"30": "new"}
	delete(cfg.Native.VolumeShortcuts["C"], "30")
	result := executeAutomationPlan(t.Context(), plan)
	want := []string{"play A", "play B", "play A", "P", "play A", "play B", "play A", "level A", "level B", "level A", "level C"}
	if !slices.Equal(calls, want) || result.OK || !strings.Contains(result.Steps[4].Error, `no native volume mapping for room="Missing"`) {
		t.Fatalf("calls=%q, result=%+v", calls, result)
	}
}

func TestAutomationSnapshotMissingInputs(t *testing.T) {
	for _, tc := range []struct {
		step              automationStep
		noRoom, noMapping string
	}{
		{automationStep{Type: "play", Query: "First"}, "native play requires rooms", "no native mapping"},
		{automationStep{Type: "volume.set", Value: intPtr(30)}, "native volume.set requires rooms", "no native volume mapping"},
	} {
		for _, input := range []struct {
			cfg   *native.Config
			rooms automationRooms
			want  string
		}{
			{nil, automationRooms{"A"}, "native backend requires config"},
			{&native.Config{}, nil, tc.noRoom},
			{&native.Config{}, automationRooms{"A"}, tc.noMapping},
		} {
			doc := &automationFile{Name: "missing", Version: "1", Defaults: automationDefaults{Backend: "native", Rooms: input.rooms}, Steps: []automationStep{tc.step}}
			plan := mustCompileAutomation(t, input.cfg, doc)
			result := executeAutomationPlan(t.Context(), plan)
			if result.OK || !strings.HasPrefix(result.Steps[0].Error, input.want) {
				t.Errorf("%s: got %+v, want %q", tc.step.Type, result, input.want)
			}
		}
	}
}

func TestRoomSnapshotExtendsWithoutReplacingEarlierRooms(t *testing.T) {
	source := snapshotFixture().Native.Playlists
	saved := snapshotRoomMappings(nil, source, []string{"A"})
	source["A"]["First"] = "new"
	saved = snapshotRoomMappings(saved, source, []string{"A", "B"})
	if saved["A"]["First"] != "one" || saved["B"]["30"] != "play B" {
		t.Fatal(saved)
	}
}
