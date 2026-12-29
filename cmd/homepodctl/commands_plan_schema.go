package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

type schemaEnvelope struct {
	Name   string         `json:"name"`
	Schema map[string]any `json:"schema"`
}

type schemaIndex struct {
	Schemas []string `json:"schemas"`
}

type planResponse struct {
	OK      bool           `json:"ok"`
	Command string         `json:"command"`
	Args    []string       `json:"args"`
	Plan    map[string]any `json:"plan"`
}

func schemaNames() []string { return slices.Sorted(maps.Keys(cliSchemas)) }

func cmdSchema(args []string) {
	flags, pos, err := parseArgs("schema", args)
	if err != nil {
		die(err)
	}
	jsonOut, _, err := parseOutputFlags(flags)
	if err != nil {
		die(err)
	}
	if len(pos) > 1 {
		die(usageErrf("usage: homepodctl schema [<name>] [--json]"))
	}

	if len(pos) == 0 {
		names := schemaNames()
		if jsonOut {
			writeJSON(schemaIndex{Schemas: names})
			return
		}
		fmt.Fprintln(checkedOutput{os.Stdout}, "Available schemas:")
		for _, name := range names {
			fmt.Fprintf(checkedOutput{os.Stdout}, "- %s\n", name)
		}
		return
	}

	name := strings.TrimSpace(pos[0])
	schema, ok := cliSchemas[name]
	if !ok {
		die(usageErrf("unknown schema %q (expected %s)", name, strings.Join(schemaNames(), ", ")))
	}
	if jsonOut {
		writeJSON(schemaEnvelope{Name: name, Schema: schema})
		return
	}
	fmt.Fprintf(checkedOutput{os.Stdout}, "schema=%s\n", name)
	writeJSON(schema)
}

func cmdPlan(args []string) {
	jsonOut, pos, err := parsePlanArgs(args)
	if err != nil {
		die(err)
	}
	if len(pos) < 1 {
		die(usageErrf("usage: homepodctl plan <run|play|volume|vol|native-run|out set|automation run> [args] [--json]"))
	}

	targetCmd, targetArgs, err := normalizePlanTarget(pos[0], pos[1:])
	if err != nil {
		die(err)
	}
	payload, err := runPlanTarget(targetCmd, targetArgs)
	if err != nil {
		die(err)
	}

	resp := planResponse{OK: true, Command: targetCmd, Args: targetArgs, Plan: payload}
	if jsonOut {
		writeJSON(resp)
		return
	}
	printPlanResponse(resp)
}

func parsePlanArgs(args []string) (bool, []string, error) {
	return scanPlanArgs(args, false, false)
}

// Plan owns --json, but a target value such as --shortcut --json remains
// literal. Error-mode detection shares this walk and tolerates invalid options.
func scanPlanArgs(args []string, jsonOut, tolerateErrors bool) (bool, []string, error) {
	pos := make([]string, 0, len(args))
	for i := 0; i < len(args); {
		arg := args[i]
		if arg == "--" {
			if len(pos) == 0 {
				pos = append(pos, args[i+1:]...)
			} else {
				pos = append(pos, args[i:]...)
			}
			break
		}
		if arg == "-h" || arg == "--help" {
			if !tolerateErrors {
				return false, nil, usageErrf("usage: homepodctl plan <run|play|volume|vol|native-run|out set|automation run> [args] [--json]")
			}
			i++
			continue
		}
		if arg == "--json" || strings.HasPrefix(arg, "--json=") {
			token, err := readFlag(flagsForCommand("plan"), args[i:])
			if err != nil && !tolerateErrors {
				return false, nil, err
			}
			jsonOut = errorModeFromFlag(token, err, jsonOut)
			i += token.count
			continue
		}
		count := 1
		if len(pos) > 0 && strings.HasPrefix(arg, "-") && arg != "-" {
			command, _ := commandLeaf(pos[0], pos[1:])
			token, _ := readFlag(flagsForCommand(command), args[i:])
			count = token.count
		}
		pos = append(pos, args[i:i+count]...)
		i += count
	}
	return jsonOut, pos, nil
}

var planTargetSubcommands = map[string]string{
	"run": "", "play": "", "volume": "", "vol": "", "native-run": "",
	"out": "set", "automation": "run",
}

func normalizePlanTarget(cmd string, args []string) (string, []string, error) {
	prefixLen := 0
	subcommand, ok := planTargetSubcommands[cmd]
	if !ok {
		return "", nil, usageErrf("plan only supports run, play, volume, vol, native-run, out set, and automation run")
	}
	if subcommand != "" {
		if len(args) == 0 || strings.TrimSpace(args[0]) != subcommand {
			if cmd == "out" {
				return "", nil, usageErrf("plan only supports `out set` (usage: homepodctl plan out set --room <name> ...)")
			}
			return "", nil, usageErrf("plan only supports `automation run` (usage: homepodctl plan automation run -f <file>)")
		}
		prefixLen = 1
	}
	targetArgs, err := canonicalPlanTargetArgs(cmd, args, prefixLen)
	return cmd, targetArgs, err
}

// plan owns the child dry-run and JSON flags. Keep them ahead of user arguments
// because target parsers handle positionals differently, while preserving a
// target delimiter and its literal suffix exactly.
func canonicalPlanTargetArgs(command string, args []string, prefixLen int) ([]string, error) {
	leaf, _ := commandLeaf(command, args)
	spec := flagsForCommand(leaf)
	targetArgs := make([]string, 0, len(args)+2)
	targetArgs = append(targetArgs, args[:prefixLen]...)
	targetArgs = append(targetArgs, "--dry-run=true", "--json=true")

	for i := prefixLen; i < len(args); {
		arg := args[i]
		if arg == "--" {
			return append(targetArgs, args[i:]...), nil
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			targetArgs = append(targetArgs, arg)
			i++
			continue
		}
		token, err := readFlag(spec, args[i:])
		if err != nil {
			return nil, usageErrf("%s: %s", leaf, err)
		}
		if token.name == "json" || token.name == "dry-run" {
			if _, value, attached := strings.Cut(arg, "="); attached {
				if _, ok := decodeBool(value, spec.legacySyntax); !ok {
					return nil, usageErrf("invalid boolean for --%s: %q", token.name, strings.TrimSpace(value))
				}
			}
		} else {
			targetArgs = append(targetArgs, args[i:i+token.count]...)
		}
		i += token.count
	}
	return targetArgs, nil
}

func runPlanTarget(cmd string, args []string) (map[string]any, error) {
	childArgs := append([]string{cmd}, args...)
	child := exec.Command(os.Args[0], childArgs...)
	if cmd == "automation" && len(args) > 0 && args[0] == "run" {
		flags, _, _, err := parseCommandArgs("automation run", args[1:])
		if err == nil && automationFilePath(flags) == "-" {
			child.Stdin = os.Stdin
		}
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	child.Stdout = &stdout
	child.Stderr = &stderr

	if err := child.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("plan target failed: %s", msg)
	}

	out := bytes.TrimSpace(stdout.Bytes())
	if len(out) == 0 {
		return nil, errors.New("plan target returned empty output")
	}
	var payload map[string]any
	if err := json.Unmarshal(out, &payload); err != nil {
		return nil, fmt.Errorf("plan target did not return valid JSON: %w", err)
	}
	return payload, nil
}

func printPlanResponse(resp planResponse) {
	if resp.Command == "automation" {
		name, _ := resp.Plan["name"].(string)
		mode, _ := resp.Plan["mode"].(string)
		ok, _ := resp.Plan["ok"].(bool)
		steps := countObjects(resp.Plan["steps"])
		fmt.Fprintf(checkedOutput{os.Stdout}, "plan command=automation name=%q mode=%s ok=%t steps=%d\n", name, mode, ok, steps)
		return
	}
	action, _ := resp.Plan["action"].(string)
	backend, _ := resp.Plan["backend"].(string)
	playlist, _ := resp.Plan["playlist"].(string)
	playlistID, _ := resp.Plan["playlistId"].(string)
	shortcut, _ := resp.Plan["shortcut"].(string)
	rooms := anyStrings(resp.Plan["rooms"])
	w := checkedOutput{os.Stdout}
	fmt.Fprintf(w, "plan command=%s action=%s backend=%s dry_run=true rooms=%s",
		resp.Command, action, backend, formatRoomList(rooms))
	writePreviewTargets(w, playlist, playlistID, shortcut)
	if volume, ok := resp.Plan["volume"].(float64); ok {
		fmt.Fprintf(w, " volume=%.0f", volume)
	}
	if shuffle, ok := resp.Plan["shuffle"].(bool); ok {
		fmt.Fprintf(w, " shuffle=%t", shuffle)
	}
	fmt.Fprintln(w)
}

func countObjects(v any) int {
	items, _ := v.([]any)
	count := 0
	for _, item := range items {
		if _, ok := item.(map[string]any); ok {
			count++
		}
	}
	return count
}

func anyStrings(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

var cliSchemas = map[string]map[string]any{
	"action-result": {
		"$schema":  "https://json-schema.org/draft/2020-12/schema",
		"type":     "object",
		"required": []any{"ok", "action"},
		"properties": map[string]any{
			"ok":                 map[string]any{"type": "boolean"},
			"action":             map[string]any{"type": "string"},
			"dryRun":             map[string]any{"type": "boolean"},
			"backend":            map[string]any{"type": "string"},
			"rooms":              map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"playlist":           map[string]any{"type": "string"},
			"playlistId":         map[string]any{"type": "string"},
			"shortcut":           map[string]any{"type": "string"},
			"volume":             map[string]any{"type": "integer", "minimum": 0, "maximum": 100},
			"shuffle":            map[string]any{"type": "boolean"},
			"nowPlaying":         map[string]any{"type": "object"},
			"confirmation":       map[string]any{"type": "string", "enum": []string{"confirmed", "unconfirmed"}},
			"confirmationReason": map[string]any{"type": "string"},
		},
	},
	"error-response": {
		"$schema":  "https://json-schema.org/draft/2020-12/schema",
		"type":     "object",
		"required": []any{"ok", "error"},
		"properties": map[string]any{
			"ok": map[string]any{"const": false},
			"error": map[string]any{
				"type":     "object",
				"required": []any{"code", "message", "exitCode"},
				"properties": map[string]any{
					"code":     map[string]any{"type": "string"},
					"message":  map[string]any{"type": "string"},
					"exitCode": map[string]any{"type": "integer"},
				},
			},
		},
	},
	"automation-result": {
		"$schema":  "https://json-schema.org/draft/2020-12/schema",
		"type":     "object",
		"required": []any{"name", "version", "mode", "ok", "steps"},
		"properties": map[string]any{
			"name":       map[string]any{"type": "string"},
			"version":    map[string]any{"type": "string"},
			"mode":       map[string]any{"type": "string"},
			"ok":         map[string]any{"type": "boolean"},
			"startedAt":  map[string]any{"type": "string"},
			"endedAt":    map[string]any{"type": "string"},
			"durationMs": map[string]any{"type": "integer"},
			"steps":      map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
		},
	},
	"plan-response": {
		"$schema":  "https://json-schema.org/draft/2020-12/schema",
		"type":     "object",
		"required": []any{"ok", "command", "args", "plan"},
		"properties": map[string]any{
			"ok":      map[string]any{"const": true},
			"command": map[string]any{"type": "string"},
			"args":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"plan":    map[string]any{"type": "object"},
		},
	},
}
