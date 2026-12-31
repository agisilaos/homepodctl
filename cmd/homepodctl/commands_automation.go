package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agisilaos/homepodctl/internal/native"
	"gopkg.in/yaml.v3"
)

type automationFile struct {
	Version  string             `json:"version" yaml:"version"`
	Name     string             `json:"name" yaml:"name"`
	Defaults automationDefaults `json:"defaults" yaml:"defaults"`
	Steps    []automationStep   `json:"steps" yaml:"steps"`
}

type automationDefaults struct {
	Backend string          `json:"backend,omitempty" yaml:"backend,omitempty"`
	Rooms   automationRooms `json:"rooms,omitempty" yaml:"rooms,omitempty"`
	Volume  *int            `json:"volume,omitempty" yaml:"volume,omitempty"`
	Shuffle *bool           `json:"shuffle,omitempty" yaml:"shuffle,omitempty"`
}

type automationStep struct {
	Type       string          `json:"type" yaml:"type"`
	Rooms      automationRooms `json:"rooms,omitempty" yaml:"rooms,omitempty"`
	Query      string          `json:"query,omitempty" yaml:"query,omitempty"`
	PlaylistID string          `json:"playlistId,omitempty" yaml:"playlistId,omitempty"`
	Value      *int            `json:"value,omitempty" yaml:"value,omitempty"`
	State      string          `json:"state,omitempty" yaml:"state,omitempty"`
	Timeout    string          `json:"timeout,omitempty" yaml:"timeout,omitempty"`
	Action     string          `json:"action,omitempty" yaml:"action,omitempty"`
}

type automationStepResult struct {
	Index      int                   `json:"index"`
	Type       string                `json:"type"`
	Input      automationStep        `json:"input"`
	Resolved   automationStepPayload `json:"resolved,omitempty"`
	OK         bool                  `json:"ok"`
	Skipped    bool                  `json:"skipped"`
	Error      string                `json:"error,omitempty"`
	DurationMS int64                 `json:"durationMs"`
}

type automationCommandResult struct {
	Name       string                 `json:"name"`
	Version    string                 `json:"version"`
	Mode       string                 `json:"mode"`
	OK         bool                   `json:"ok"`
	StartedAt  string                 `json:"startedAt"`
	EndedAt    string                 `json:"endedAt"`
	DurationMS int64                  `json:"durationMs"`
	Steps      []automationStepResult `json:"steps"`
}

type automationInitResult struct {
	Preset  string `json:"preset"`
	Name    string `json:"name"`
	Content string `json:"content"`
}

func cmdAutomation(ctx context.Context, cfg *native.Config, args []string) {
	if len(args) == 0 {
		die(usageErrf("usage: homepodctl automation <run|validate|plan|init> [args]"))
	}
	switch args[0] {
	case "run":
		cmdAutomationRun(ctx, cfg, args[1:])
	case "validate":
		cmdAutomationPreview("validate", nil, args[1:])
	case "plan":
		cmdAutomationPreview("plan", cfg, args[1:])
	case "init":
		cmdAutomationInit(args[1:])
	default:
		die(usageErrf("unknown automation subcommand: %q (use run, validate, plan or init)", args[0]))
	}
}

func automationCommandPlan(mode string, cfg *native.Config, args []string) (resolvedAutomationPlan, outputOptions) {
	flags, pos, err := parseArgs("automation "+mode, args)
	if err != nil {
		die(err)
	}
	if len(pos) != 0 {
		if mode == "run" {
			die(usageErrf("usage: homepodctl automation run -f <file|-> [--dry-run] [--json] [--no-input]"))
		}
		die(usageErrf("usage: homepodctl automation %s -f <file|-> [--json]", mode))
	}
	path := automationFilePath(flags)
	if path == "" {
		die(usageErrf("--file is required (use -f <path> or -f - for stdin)"))
	}
	// A pipe can stay open indefinitely. Reject invalid flags without reading it,
	// but preserve file and validation error precedence for ordinary paths.
	opts, flagErr := automationOptions(flags)
	if path == "-" && flagErr != nil {
		die(flagErr)
	}
	doc, err := loadAutomationFile(path)
	if err != nil {
		die(err)
	}
	plan, err := compileAutomationPlan(cfg, doc)
	if err != nil {
		die(err)
	}
	if flagErr != nil {
		die(flagErr)
	}
	return plan, opts
}

func automationFilePath(flags parsedArgs) string {
	if path := strings.TrimSpace(flags.string("file")); path != "" {
		return path
	}
	return strings.TrimSpace(flags.string("f"))
}

func automationOptions(flags parsedArgs) (outputOptions, error) {
	dryRun, _, err := flags.boolStrict("dry-run")
	if err != nil {
		return outputOptions{}, err
	}
	jsonOut, _, err := flags.boolStrict("json")
	if err != nil {
		return outputOptions{}, err
	}
	if _, _, err := flags.boolStrict("no-input"); err != nil {
		return outputOptions{}, err
	}
	return outputOptions{DryRun: dryRun, JSON: jsonOut}, nil
}

func cmdAutomationRun(ctx context.Context, cfg *native.Config, args []string) {
	plan, opts := automationCommandPlan("run", cfg, args)
	if opts.DryRun {
		emitAutomationResult(previewAutomationPlan("dry-run", plan), opts.JSON)
		return
	}
	result := executeAutomationPlan(ctx, plan)
	emitAutomationResult(result, opts.JSON)
	if !result.OK {
		// Step errors are reported in the result; all failed runs share exit 1.
		exitCode(exitGeneric)
	}
}

func cmdAutomationPreview(mode string, cfg *native.Config, args []string) {
	plan, opts := automationCommandPlan(mode, cfg, args)
	emitAutomationResult(previewAutomationPlan(mode, plan), opts.JSON)
}

func cmdAutomationInit(args []string) {
	flags, positionals, err := parseArgs("automation init", args)
	if err != nil {
		die(err)
	}
	if len(positionals) != 0 {
		die(usageErrf("usage: homepodctl automation init --preset <name> [--name <string>] [--json]"))
	}
	preset := strings.TrimSpace(flags.string("preset"))
	if preset == "" {
		die(usageErrf("--preset is required (expected %s)", strings.Join(automationPresetNames(), ", ")))
	}
	doc, err := automationPreset(preset)
	if err != nil {
		die(err)
	}
	name := strings.TrimSpace(flags.string("name"))
	if !utf8.ValidString(name) {
		die(usageErrf("automation init --name must be valid UTF-8"))
	}
	if name != "" {
		doc.Name = name
	}
	b, err := yaml.Marshal(doc)
	if err != nil {
		die(fmt.Errorf("encode preset: %w", err))
	}
	jsonOut, _, err := flags.boolStrict("json")
	if err != nil {
		die(err)
	}
	if jsonOut {
		writeJSON(automationInitResult{Preset: preset, Name: doc.Name, Content: string(b)})
		return
	}
	fmt.Fprint(checkedOutput{os.Stdout}, string(b))
}

func automationResultFromPlan(mode string, plan resolvedAutomationPlan) automationCommandResult {
	steps := make([]automationStepResult, len(plan.Steps))
	for i, st := range plan.Steps {
		steps[i] = automationStepResult{
			Index: i, Type: st.Payload.stepType(), Input: st.Input,
			Resolved: st.Payload, OK: true,
		}
	}
	return automationCommandResult{
		Name: plan.Name, Version: plan.Version, Mode: mode, OK: true, Steps: steps,
	}
}

// Previews describe no execution, so their duration remains zero.
func previewAutomationPlan(mode string, plan resolvedAutomationPlan) automationCommandResult {
	result := automationResultFromPlan(mode, plan)
	now := time.Now()
	setAutomationTiming(&result, now, now)
	return result
}

func setAutomationTiming(result *automationCommandResult, started, ended time.Time) {
	result.StartedAt = started.UTC().Format(time.RFC3339Nano)
	result.EndedAt = ended.UTC().Format(time.RFC3339Nano)
	result.DurationMS = ended.Sub(started).Milliseconds()
}

func emitAutomationResult(result automationCommandResult, jsonOut bool) {
	if jsonOut {
		writeJSON(result)
		return
	}
	if quiet {
		return
	}
	fmt.Fprintf(checkedOutput{os.Stdout}, "automation name=%q mode=%s ok=%t steps=%d\n", result.Name, result.Mode, result.OK, len(result.Steps))
	for _, st := range result.Steps {
		detail := ""
		switch {
		case st.Skipped:
			detail = " skipped=true"
		case !st.OK:
			detail = fmt.Sprintf(" failed (JSON field steps[%d].error)", st.Index)
		}
		fmt.Fprintf(checkedOutput{os.Stdout}, "%d/%d %s ok=%t%s\n", st.Index+1, len(result.Steps), st.Type, st.OK, detail)
	}
}

type automationPresetDefinition struct {
	name  string
	build func() automationFile
}

func playbackPreset(name, query string, rooms []string, volume int, shuffle bool, timeout string) automationPresetDefinition {
	return automationPresetDefinition{name, func() automationFile {
		return automationFile{
			Version: "1", Name: name,
			Defaults: automationDefaults{Backend: "airplay", Rooms: slices.Clone(rooms), Volume: intPtr(volume), Shuffle: boolPtr(shuffle)},
			Steps: []automationStep{
				{Type: "out.set", Rooms: slices.Clone(rooms)},
				{Type: "play", Query: query},
				{Type: "volume.set", Value: intPtr(volume)},
				{Type: "wait", State: "playing", Timeout: timeout},
			},
		}
	}}
}

var automationPresets = []automationPresetDefinition{
	playbackPreset("morning", "Morning Mix", []string{"Bedroom"}, 30, false, "20s"),
	playbackPreset("focus", "Deep Focus", []string{"Office"}, 25, false, "20s"),
	playbackPreset("winddown", "Evening Ambient", []string{"Bedroom"}, 20, false, "20s"),
	playbackPreset("party", "Party Mix", []string{"Living Room", "Kitchen"}, 55, true, "30s"),
	{"reset", func() automationFile {
		return automationFile{
			Version:  "1",
			Name:     "reset",
			Defaults: automationDefaults{Backend: "airplay", Rooms: []string{"Bedroom"}, Volume: intPtr(25)},
			Steps:    []automationStep{{Type: "transport", Action: "stop"}, {Type: "out.set", Rooms: []string{"Bedroom"}}, {Type: "volume.set", Value: intPtr(25)}},
		}
	}},
}

func automationPresetNames() []string {
	names := make([]string, 0, len(automationPresets))
	for _, preset := range automationPresets {
		names = append(names, preset.name)
	}
	return names
}

func automationPreset(name string) (automationFile, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, preset := range automationPresets {
		if preset.name == key {
			return preset.build(), nil
		}
	}
	return automationFile{}, usageErrf("unknown preset %q (expected %s)", name, strings.Join(automationPresetNames(), ", "))
}

func intPtr(v int) *int { return &v }

func boolPtr(v bool) *bool { return &v }
