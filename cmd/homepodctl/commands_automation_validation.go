package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agisilaos/homepodctl/internal/inputdiag"

	"gopkg.in/yaml.v3"
)

type automationRooms []string

// YAML drops null elements from []string. Preserve their indices as blank
// names so validation rejects them just as it does for JSON.
func (rooms *automationRooms) UnmarshalYAML(node *yaml.Node) error {
	var entries []*string
	if err := node.Decode(&entries); err != nil {
		return err
	}
	names := make(automationRooms, len(entries))
	for i, name := range entries {
		if name != nil {
			names[i] = *name
		}
	}
	*rooms = names
	return nil
}

func loadAutomationFile(path string) (*automationFile, error) {
	b, err := readAutomationInput(path)
	if err != nil {
		return nil, err
	}
	doc, err := parseAutomationBytes(b)
	if err != nil {
		if strings.TrimSpace(path) == "-" {
			return nil, fmt.Errorf("stdin: %w", err)
		}
		return nil, fmt.Errorf("automation file %q: %w", path, err)
	}
	return doc, nil
}

func readAutomationInput(path string) ([]byte, error) {
	if strings.TrimSpace(path) == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return b, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read automation file %q: %w", path, err)
	}
	return b, nil
}

func parseAutomationBytes(source []byte) (*automationFile, error) {
	b := bytes.TrimLeftFunc(source, unicode.IsSpace)
	skipped := len(source) - len(b)
	b = bytes.TrimRightFunc(b, unicode.IsSpace)
	if len(b) == 0 {
		return nil, automationValidationErrf("automation file is empty")
	}
	var doc automationFile
	if b[0] == '{' {
		if err := inputdiag.UTF8(source); err != nil {
			return nil, automationValidationErrf("invalid automation JSON: %v", err)
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			return nil, automationValidationErrf("invalid automation JSON: %v", inputdiag.JSON(source, skipped, err))
		}
		return &doc, nil
	}
	// Preserve the existing first-line dedent, but restore leading blank
	// lines so YAML diagnostics refer to the original document.
	if n := bytes.Count(source[:skipped], []byte{'\n'}); n > 0 {
		b = append(bytes.Repeat([]byte{'\n'}, n), b...)
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, automationValidationErrf("invalid automation YAML: %v", err)
	}
	if err := checkYAMLText(&doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

// YAML can decode !!binary into arbitrary Go strings. Check even unused
// fields because the original step is included in the JSON report.
func checkYAMLText(doc *automationFile) error {
	if !utf8.ValidString(doc.Version) {
		return automationValidationErrf("version: invalid UTF-8")
	}
	if !utf8.ValidString(doc.Name) {
		return automationValidationErrf("name: invalid UTF-8")
	}
	if !utf8.ValidString(doc.Defaults.Backend) {
		return automationValidationErrf("defaults.backend: invalid UTF-8")
	}
	for i, room := range doc.Defaults.Rooms {
		if !utf8.ValidString(room) {
			return automationValidationErrf("defaults.rooms[%d]: invalid UTF-8", i)
		}
	}
	for i, st := range doc.Steps {
		for _, field := range [...]struct{ key, value string }{
			{"type", st.Type}, {"query", st.Query}, {"playlistId", st.PlaylistID},
			{"state", st.State}, {"timeout", st.Timeout}, {"action", st.Action},
		} {
			if !utf8.ValidString(field.value) {
				return automationValidationErrf("steps[%d].%s: invalid UTF-8", i, field.key)
			}
		}
		for j, room := range st.Rooms {
			if !utf8.ValidString(room) {
				return automationValidationErrf("steps[%d].rooms[%d]: invalid UTF-8", i, j)
			}
		}
	}
	return nil
}

func validateAutomation(doc *automationFile) error {
	if doc == nil {
		return automationValidationErrf("automation file is required")
	}
	if strings.TrimSpace(doc.Version) != "1" {
		return automationValidationErrf("version: expected \"1\"")
	}
	if strings.TrimSpace(doc.Name) == "" {
		return automationValidationErrf("name: required")
	}
	if err := validateAutomationDefaults("defaults", doc.Defaults); err != nil {
		return err
	}
	if len(doc.Steps) == 0 {
		return automationValidationErrf("steps: must contain at least one step")
	}
	for i, st := range doc.Steps {
		if err := validateAutomationStep(i, st); err != nil {
			return err
		}
	}
	return nil
}

func validateAutomationDefaults(path string, d automationDefaults) error {
	if d.Backend != "" && !validBackend(d.Backend) {
		return automationValidationErrf("%s.backend: expected airplay or native", path)
	}
	if d.Volume != nil && (*d.Volume < 0 || *d.Volume > 100) {
		return automationValidationErrf("%s.volume: expected 0..100", path)
	}
	return validateAutomationRooms(path, d.Rooms)
}

func validateAutomationRooms(path string, rooms []string) error {
	for i, r := range rooms {
		if strings.TrimSpace(r) == "" {
			return automationValidationErrf("%s.rooms[%d]: must be non-empty", path, i)
		}
	}
	return nil
}

func validateAutomationStep(i int, st automationStep) error {
	path := fmt.Sprintf("steps[%d]", i)
	t := strings.TrimSpace(st.Type)
	if t == "" {
		return automationValidationErrf("%s.type: required", path)
	}
	switch t {
	case "out.set":
		if len(st.Rooms) == 0 {
			return automationValidationErrf("%s.rooms: required for out.set", path)
		}
		return validateAutomationRooms(path, st.Rooms)
	case "play":
		if st.Rooms != nil {
			return automationValidationErrf("%s.rooms: play does not support a room list here, use defaults.rooms", path)
		}
		hasQ := strings.TrimSpace(st.Query) != ""
		hasID := strings.TrimSpace(st.PlaylistID) != ""
		if hasQ == hasID {
			return automationValidationErrf("%s: play requires exactly one of query or playlistId", path)
		}
	case "volume.set":
		if st.Value == nil {
			return automationValidationErrf("%s.value: required for volume.set", path)
		}
		if *st.Value < 0 || *st.Value > 100 {
			return automationValidationErrf("%s.value: expected 0..100", path)
		}
		return validateAutomationRooms(path, st.Rooms)
	case "wait":
		s := strings.TrimSpace(st.State)
		if s != "playing" && s != "paused" && s != "stopped" {
			return automationValidationErrf("%s.state: expected playing|paused|stopped", path)
		}
		if strings.TrimSpace(st.Timeout) == "" {
			return automationValidationErrf("%s.timeout: required", path)
		}
		d, err := time.ParseDuration(st.Timeout)
		if err != nil {
			return automationValidationErrf("%s.timeout: invalid duration", path)
		}
		if d < time.Second || d > 10*time.Minute {
			return automationValidationErrf("%s.timeout: expected between 1s and 10m", path)
		}
	case "transport":
		if strings.TrimSpace(st.Action) != "stop" {
			return automationValidationErrf("%s.action: only \"stop\" is supported in v1", path)
		}
	default:
		return automationValidationErrf("%s.type: unsupported step type %q", path, st.Type)
	}
	return nil
}
