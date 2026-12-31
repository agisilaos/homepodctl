package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestRoutineEncoding(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	const prefix = "\r\n\u2003{\"version\":\"1\",\"name\":\"月\",\"steps\":[{\"type\":\"transport\",\"action\":\"stop\"},{\"type\":\"play\",\"query\":\"�"
	const suffix = "\"}]}"
	corrupt := prefix + "\xffPRIVATE" + suffix
	location := fmt.Sprintf("invalid UTF-8 (line 2, byte column %d)", len(prefix)-1)
	path := filepath.Join(t.TempDir(), "Night 月.json")
	if err := os.WriteFile(path, []byte(corrupt), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"automation", "validate"}, {"automation", "plan"}, {"automation", "run"}, {"--quiet", "automation", "run"}} {
		requireCommandError(t, cli.runInput(t, corrupt, append(args, "-f", "-", "--json")...), 3, "AUTOMATION_VALIDATION_ERROR", "stdin", location)
	}
	requireCommandError(t, cli.run(t, "automation", "plan", "-f", path, "--json"), 3, "AUTOMATION_VALIDATION_ERROR", path, location)
	requireCommandError(t, cli.runInput(t, corrupt, "plan", "automation", "run", "-f", "-", "--json"), 1, "GENERIC_ERROR", "AUTOMATION_VALIDATION_ERROR", "exit 3", location)
	for _, args := range [][]string{{"validate"}, {"plan"}, {"run", "--dry-run"}} {
		argv := append([]string{"automation"}, args...)
		got := cli.runInput(t, prefix+"\\u03c0"+suffix, append(argv, "-f", "-", "--json")...)
		var result struct {
			Steps []struct{ Input, Resolved automationStep }
		}
		if got.ExitCode != 0 || got.Stderr != "" || json.Unmarshal([]byte(got.Stdout), &result) != nil || len(result.Steps) != 2 || result.Steps[1].Input.Query != "�π" || result.Steps[1].Resolved.Query != "�π" {
			t.Fatal(got)
		}
	}
}

func TestRoutineNameEncoding(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	args := []string{"automation", "init", "--preset", "morning", "--name", "PRIVATE\xff"}
	requireCommandError(t, cli.run(t, append(args, "--json")...), 2, "USAGE_ERROR", "--name", "UTF-8")
	if got := cli.run(t, args...); got.ExitCode != 2 || got.Stdout != "" || !strings.Contains(got.Stderr, "UTF-8") {
		t.Fatal(got)
	}
	args[len(args)-1] = "月�"
	got := cli.run(t, args...)
	doc, err := parseAutomationBytes([]byte(got.Stdout))
	if got.ExitCode != 0 || err != nil || doc.Name != "月�" {
		t.Fatal(got, err)
	}
}

// BOM-marked UTF-16 goes through the YAML reader even for a flow mapping
// that looks like JSON. Preserve its valid text without changing dispatch.
func TestRoutineBOMText(t *testing.T) {
	for _, source := range []string{
		"{\"version\":\"1\",\"name\":\"月�\",\"steps\":[{\"type\":\"play\",\"query\":\"🎵\"}]}",
		"version: \"1\"\nname: 月�\nsteps: [{type: play, query: 🎵}]",
	} {
		for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
			var buf bytes.Buffer
			if err := binary.Write(&buf, order, utf16.Encode([]rune("\ufeff"+source))); err != nil {
				t.Fatal(err)
			}
			doc, err := parseAutomationBytes(buf.Bytes())
			if err != nil || doc.Name != "月�" || len(doc.Steps) != 1 || doc.Steps[0].Query != "🎵" {
				t.Fatalf("%v: %+v %v", order, doc, err)
			}
		}
	}
}

func TestRoutineYAMLBinaryText(t *testing.T) {
	const header = "version: \"1\"\nname: Night\n"
	const steps = "steps:\n  - {type: transport, action: stop}\n  - {type: play, query: !!binary Qv8=}"
	cli := newOfflineRoomCLI(t)
	requireCommandError(t, cli.runInput(t, header+steps, "automation", "run", "-f", "-", "--json"), 3, "AUTOMATION_VALIDATION_ERROR", "stdin", "steps[1].query", "invalid UTF-8")
	for _, tc := range []struct{ body, path string }{
		{"defaults: {rooms: [A, !!binary Qv8=]}", "defaults.rooms[1]"},
		{"steps: [{type: out.set, rooms: [!!binary Qv8=]}]", "steps[0].rooms[0]"},
		{"steps: [{type: play, playlistId: !!binary Qv8=}]", "steps[0].playlistId"},
		{"steps: [{type: transport, action: stop, query: !!binary Qv8=}]", "steps[0].query"},
	} {
		doc, err := parseAutomationBytes([]byte(header + tc.body))
		if err == nil || doc != nil || !strings.Contains(err.Error(), tc.path) || !strings.Contains(err.Error(), "invalid UTF-8") {
			t.Errorf("%s: %+v %v", tc.path, doc, err)
		}
	}
	valid := strings.Replace(steps, "Qv8=", "77+9", 1)
	doc, err := parseAutomationBytes([]byte(header + valid))
	if err != nil || len(doc.Steps) != 2 || doc.Steps[1].Query != "�" {
		t.Fatal(doc, err)
	}
}
