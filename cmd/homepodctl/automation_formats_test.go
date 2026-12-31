package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agisilaos/homepodctl/internal/native"
	"gopkg.in/yaml.v3"
)

func routineFormats(t *testing.T, doc automationFile) (js, yml []byte) {
	t.Helper()
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	// Convert JSON to block YAML so parseAutomationBytes takes the YAML path.
	// Keep generated text in double quotes. yaml.v3 can drop a leading
	// newline when emitting a block scalar inside a sequence.
	var root yaml.Node
	if err := yaml.Unmarshal(js, &root); err != nil {
		t.Fatal(err)
	}
	blockRoutine(&root)
	yml, err = yaml.Marshal(&root)
	if err != nil {
		t.Fatal(err)
	}
	return js, yml
}

func blockRoutine(n *yaml.Node) {
	if n.Kind != yaml.ScalarNode {
		n.Style = 0
	}
	for _, child := range n.Content {
		blockRoutine(child)
	}
}

func FuzzAutomationFormats(f *testing.F) {
	f.Add("🎙", "\n0", false, byte(1))
	f.Add("001", "false", false, byte(0))
	f.Add("2020-03-04", "  yes  ", true, byte(2))
	f.Add("🎵", "\"Focus\"\n--dry-run", false, byte(1))
	f.Add("null", "  夜曲  ", true, byte(3))
	f.Fuzz(func(t *testing.T, room, query string, nativeMode bool, index byte) {
		// Use the common printable subset. YAML can normalize line separators.
		for _, s := range []string{room, query} {
			if len(s) > 512 || strings.TrimSpace(s) == "" || !utf8.ValidString(s) || strings.IndexFunc(s, func(r rune) bool { return r != '\n' && !unicode.IsPrint(r) }) != -1 {
				return
			}
		}
		backend := "airplay"
		wantQuery := query
		if nativeMode {
			backend = "native"
			wantQuery = strings.TrimSpace(query)
		}
		doc := automationFile{
			Version: "1", Name: "Example",
			Defaults: automationDefaults{Backend: backend, Rooms: automationRooms{room}, Volume: intPtr(0), Shuffle: boolPtr(false)},
			Steps: []automationStep{
				{Type: "play", Query: query},
				{Type: "volume.set", Value: intPtr(30)},
				{Type: "volume.set", Rooms: automationRooms{"Override"}, Value: intPtr(0)},
				{Type: "play", Query: "  ", PlaylistID: " A "},
			},
		}
		cfg := &native.Config{Defaults: native.DefaultsConfig{Rooms: []string{"Saved"}, Volume: intPtr(35), Shuffle: true}}
		js, yml := routineFormats(t, doc)
		for _, raw := range [][]byte{js, yml} {
			decoded, err := parseAutomationBytes(raw)
			if err != nil || !reflect.DeepEqual(decoded, &doc) {
				t.Fatalf("round trip %q: %+v %v", raw, decoded, err)
			}
			plan := mustCompileAutomation(t, cfg, decoded)
			again := mustCompileAutomation(t, cfg, decoded)
			if !reflect.DeepEqual(plan, again) || !reflect.DeepEqual(decoded, &doc) || len(plan.Steps) != 4 {
				t.Fatalf("unstable compilation: %q", raw)
			}
			play := automationPlay{Backend: backend, Rooms: []string{room}, Query: wantQuery}
			if !nativeMode {
				play.Volume = intPtr(0)
				play.Shuffle = boolPtr(false)
			}
			byID := play
			byID.Query = ""
			byID.PlaylistID = "A"
			want := []automationStepPayload{
				play,
				automationVolumeSet{Backend: backend, Rooms: []string{room}, Value: 30},
				automationVolumeSet{Backend: backend, Rooms: []string{"Override"}, Value: 0},
				byID,
			}
			for i, step := range plan.Steps {
				if !reflect.DeepEqual(step.Payload, want[i]) {
					t.Fatalf("%q step %d: %+v, want %+v", raw, i, step.Payload, want[i])
				}
			}
		}
		i := int(index) % len(doc.Steps)
		doc.Steps[i] = automationStep{Type: "wait", State: "paused", Timeout: "999ms"}
		js, yml = routineFormats(t, doc)
		for _, raw := range [][]byte{js, yml} {
			d, err := parseAutomationBytes(raw)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := compileAutomationPlan(cfg, d)
			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("steps[%d].timeout", i)) || !reflect.DeepEqual(plan, resolvedAutomationPlan{}) {
				t.Fatalf("invalid step %d: %+v %v", i, plan, err)
			}
		}
	})
}

func TestWaitFormatBoundaries(t *testing.T) {
	for text, want := range map[string]time.Duration{
		"0.999999999s": 0, "1s": time.Second, "0.5s500ms": time.Second, "1.25s": 1250 * time.Millisecond, "600.0s": 10 * time.Minute, "10m": 10 * time.Minute, "10m1ns": 0,
	} {
		doc := automationFile{Version: "1", Name: "timing", Steps: []automationStep{{Type: "play", Query: "Mix"}, {Type: "wait", Timeout: text, State: " paused "}}}
		js, yml := routineFormats(t, doc)
		for _, raw := range [][]byte{js, yml} {
			decoded, err := parseAutomationBytes(raw)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := compileAutomationPlan(nil, decoded)
			if want == 0 {
				if err == nil || !strings.Contains(err.Error(), "steps[1].timeout") || len(plan.Steps) != 0 {
					t.Errorf("%s accepted: %v", text, err)
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			step := plan.Steps[1]
			wait := step.Payload.(automationWait)
			if wait.State != "paused" || step.Input.State != " paused " || wait.Timeout != text || wait.timeout != want {
				t.Errorf("%q: %+v", raw, step)
			}
		}
	}
}

func TestRoutinePreviewSources(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	for _, setting := range [][]string{{"defaults.rooms", "Living Room"}, {"defaults.volume", "0"}, {"defaults.shuffle", "false"}} {
		if got := cli.run(t, append([]string{"config", "set"}, setting...)...); got.ExitCode != 0 {
			t.Fatal(got)
		}
	}
	doc := automationFile{Version: "1", Name: "Night 月", Steps: []automationStep{
		{Type: "play", Query: "Focus🎵\n\"Mix\""}, {Type: "volume.set", Value: intPtr(0)}, {Type: "transport", Action: "stop"},
	}}
	js, yml := routineFormats(t, doc)
	file := filepath.Join(t.TempDir(), "Night 月.yaml")
	if err := os.WriteFile(file, yml, 0600); err != nil {
		t.Fatal(err)
	}
	type result struct {
		OK         bool
		Name, Mode string
		Steps      []struct {
			Input    automationStep
			Resolved json.RawMessage
		}
	}
	var reference result
	for _, tc := range []struct {
		args []string
		mode string
	}{
		{[]string{"automation", "validate", "-f", "-"}, "validate"},
		{[]string{"automation", "plan", "-f", file}, "plan"},
		{[]string{"automation", "run", "-f", "-", "--dry-run"}, "dry-run"},
		{[]string{"plan", "automation", "run", "-f", file}, "dry-run"},
	} {
		got := cli.runInput(t, string(js), append(tc.args, "--json")...)
		if got.ExitCode != 0 || got.Stderr != "" {
			t.Fatal(got)
		}
		payload := []byte(got.Stdout)
		if tc.args[0] == "plan" {
			var wrapper struct{ Plan json.RawMessage }
			if err := json.Unmarshal(payload, &wrapper); err != nil {
				t.Fatal(err)
			}
			payload = wrapper.Plan
		}
		var r result
		if err := json.Unmarshal(payload, &r); err != nil || !r.OK || r.Name != doc.Name || r.Mode != tc.mode || len(r.Steps) != 3 {
			t.Fatal(got, err)
		}
		for i, st := range r.Steps {
			if !reflect.DeepEqual(st.Input, doc.Steps[i]) {
				t.Fatalf("step %d: %+v", i, st)
			}
		}
		var play automationPlay
		if err := json.Unmarshal(r.Steps[0].Resolved, &play); err != nil {
			t.Fatal(err)
		}
		if play.Query != doc.Steps[0].Query {
			t.Fatalf("lost query: %+v", play)
		}
		if tc.mode == "validate" {
			if play.Volume != nil || play.Shuffle != nil || len(play.Rooms) != 0 {
				t.Fatalf("inherited defaults: %+v", play)
			}
			continue
		}
		if !slices.Equal(play.Rooms, []string{"Living Room"}) || play.Volume == nil || *play.Volume != 0 || play.Shuffle == nil || *play.Shuffle {
			t.Fatalf("lost defaults: %+v", play)
		}
		if tc.mode == "plan" {
			reference = r
			continue
		}
		for i, st := range r.Steps {
			var want, actual any
			if json.Unmarshal(reference.Steps[i].Resolved, &want) != nil || json.Unmarshal(st.Resolved, &actual) != nil || !reflect.DeepEqual(actual, want) {
				t.Fatalf("step %d: %s vs %s", i, st.Resolved, reference.Steps[i].Resolved)
			}
		}
	}
}
