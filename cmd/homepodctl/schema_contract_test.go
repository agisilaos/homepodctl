package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

func TestSchemaInventoryAndEnvelopes(t *testing.T) {
	var index schemaIndex
	raw := captureStdout(t, func() { cmdSchema([]string{"--json"}) })
	if err := json.Unmarshal([]byte(raw), &index); err != nil {
		t.Fatal(err)
	}
	expected := strings.Fields("action-result aliases automation-init automation-result config-validation config-value devices doctor-report error-response plan-response playlists setup-result status-result")
	if !slices.Equal(index.Schemas, expected) {
		t.Fatalf("schema inventory: %v", index.Schemas)
	}
	for _, name := range index.Schemas {
		raw := captureStdout(t, func() { cmdSchema([]string{name, "--json"}) })
		var doc schemaEnvelope
		if err := json.Unmarshal([]byte(raw), &doc); err != nil || doc.Name != name || doc.Schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
			t.Errorf("%s: %v, %s", name, err, raw)
		}
	}
}

// Check representative wire shapes in both directions. Even a permissive
// schema should explicitly document every emitted property.
func TestSchemasDescribeReceipts(t *testing.T) {
	device := music.AirPlayDevice{Name: "Office", Kind: "HomePod", NetworkAddress: "example", PersistentID: "D", Available: true, Selected: true}
	playlist := music.UserPlaylist{PersistentID: "A", Name: "Νύχτα", Smart: true, Genius: true}
	doctor := doctorReport{Checks: []doctorCheck{{Name: "config", Status: "fail", Message: "missing", Tip: "repair"}}}
	plan := mustCompileAutomation(t, nil, &automationFile{Version: "1", Name: "sample", Steps: []automationStep{
		{Type: "out.set", Rooms: []string{"Office"}}, {Type: "play", PlaylistID: "A"}, {Type: "play", Query: "Mix"},
		{Type: "volume.set", Value: intPtr(0)}, {Type: "wait", State: "playing", Timeout: "2s"}, {Type: "transport", Action: "stop"},
	}, Defaults: automationDefaults{Rooms: []string{"Office"}, Volume: intPtr(0), Shuffle: boolPtr(false)}})
	run := automationResultFromPlan("run", plan)
	run.OK = false
	run.Steps[0].OK, run.Steps[0].Error = false, "unavailable"
	for i := 1; i < len(run.Steps); i++ {
		run.Steps[i].OK, run.Steps[i].Skipped = false, true
	}
	samples := map[string][]any{
		"status-result": {
			statusResult{
				OK: true, Player: "playing", Volume: intPtr(0), Track: &statusTrack{"Song", "Artist", "Album"},
				Outputs: []statusOutput{{Room: "Office", DeviceName: "Office", Kind: "HomePod"}}, Route: []string{"Office"},
			},
			statusResult{Player: "unknown", Connection: statusConnection{Music: "missing", Automation: "unknown", Message: "missing"}},
		},
		"devices":   {[]music.AirPlayDevice{}, []music.AirPlayDevice{device}},
		"playlists": {[]music.UserPlaylist{playlist}},
		"aliases": {
			buildAliasRows(&native.Config{
				Defaults: native.DefaultsConfig{Rooms: []string{"Office"}, Backend: "airplay"},
				Aliases:  map[string]native.Alias{"mix": {PlaylistID: "A"}, "invalid": {Playlist: "Focus", PlaylistID: " "}},
			}),
			buildAliasRows(&native.Config{Aliases: map[string]native.Alias{"wake": {Shortcut: "Wake"}}}),
		},
		"doctor-report": {doctor},
		"config-value": {
			map[string]any{"path": "defaults.volume", "value": nil},
			map[string]any{"path": "defaults.rooms", "value": []string{"Office"}},
			map[string]any{"path": "defaults.shuffle", "value": false},
			map[string]any{"path": "defaults.volume", "value": 0},
			map[string]any{"path": "defaults.backend", "value": "native"},
		},
		"config-validation": {configValidateResult{OK: true}, configValidateResult{Errors: []string{"invalid"}}},
		"setup-result": {setupResult{
			Doctor: doctor, Discovery: &setupDiscovery{
				Rooms: []setupRoom{{Name: "Room", State: "missing"}}, Playlist: setupPlaylist{State: "found", Name: "Mix"},
			},
			Devices: []music.AirPlayDevice{device}, Playlists: []music.UserPlaylist{playlist},
			Warnings: []string{"warning"}, Next: []string{"homepodctl status"}, Defaults: native.DefaultsConfig{PlaylistID: "A"},
		}},
		"automation-result": {run},
		"action-result": {
			actionResult{OK: true, Action: "play", Confirmation: "unconfirmed", ConfirmationReason: "missing",
				NowPlaying: &music.NowPlaying{PlayerState: "playing", PlaylistID: "A"}},
			actionResult{OK: true, Action: "play", NowPlaying: &music.NowPlaying{
				Track:   music.NowPlayingTrack{Name: "Song", Artist: "Artist", Album: "Album", PersistentID: "B"},
				Outputs: []music.AirPlayDevice{device},
			}},
		},
		"error-response": {jsonErrorResponse{Error: jsonErrorPayload{"USAGE_ERROR", "invalid", 2}}},
		"plan-response":  {planResponse{OK: true, Command: "play", Args: []string{"--dry-run"}, Plan: map[string]any{}}},
	}
	raw := captureStdout(t, func() { cmdAutomationInit([]string{"--preset", "focus", "--json"}) })
	var init automationInitResult
	if err := json.Unmarshal([]byte(raw), &init); err != nil {
		t.Fatal(err)
	}
	doc, err := parseAutomationBytes([]byte(init.Content))
	if err != nil || doc.Name != init.Name || validateAutomation(doc) != nil {
		t.Fatalf("init: %v %s", err, raw)
	}
	samples["automation-init"] = []any{init}
	for name, receipts := range samples {
		t.Run(name, func(t *testing.T) {
			schema := decodeWire(t, cliSchemas()[name])
			for _, receipt := range receipts {
				checkWireFields(t, name, schema, decodeWire(t, receipt))
			}
		})
	}
}

func decodeWire(t *testing.T, value any) any {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var decoded any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func checkWireFields(t *testing.T, path string, schema, value any) {
	t.Helper()
	node, ok := schema.(map[string]any)
	if !ok {
		t.Errorf("%s is undocumented", path)
		return
	}
	switch v := value.(type) {
	case map[string]any:
		props, _ := node["properties"].(map[string]any)
		required, _ := node["required"].([]any)
		for _, field := range required {
			if _, present := v[field.(string)]; !present {
				t.Errorf("%s absent required field %s", path, field)
			}
		}
		for key, child := range v {
			checkWireFields(t, path+"."+key, props[key], child)
		}
	case []any:
		for _, child := range v {
			checkWireFields(t, path+"[]", node["items"], child)
		}
	case nil:
		types, _ := node["type"].([]any)
		if !slices.Contains(types, any("null")) {
			t.Errorf("%s must allow null", path)
		}
	}
}
