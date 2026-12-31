package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/agisilaos/homepodctl/internal/inputdiag"
)

const planUsage = "usage: homepodctl plan <run|play|volume|vol|native-run|out set|automation run> [args] [--json]"

type planResponse struct {
	OK      bool           `json:"ok"`
	Command string         `json:"command"`
	Args    []string       `json:"args"`
	Plan    map[string]any `json:"plan"`
}

func cmdPlan(args []string) {
	jsonOut, pos, err := parsePlanArgs(args)
	if err != nil {
		die(err)
	}
	if len(pos) < 1 {
		die(usageErrf(planUsage))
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
		if helpToken(arg) {
			if !tolerateErrors {
				return false, nil, usageErrf(planUsage)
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
		// The wrapper has its own exit status. Preserve the child's diagnosis
		// without embedding a second JSON document in the message.
		var failure jsonErrorResponse
		if !verbose && json.Unmarshal(stderr.Bytes(), &failure) == nil && !failure.OK &&
			failure.Error.Code != "" && failure.Error.Message != "" && failure.Error.ExitCode > 0 {
			detail := failure.Error
			return nil, fmt.Errorf("plan target failed (%s, exit %d): %s", detail.Code, detail.ExitCode, detail.Message)
		}
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("plan target failed: %s", msg)
	}

	return decodePlanPreview(cmd, stdout.Bytes())
}

func decodePlanPreview(cmd string, output []byte) (map[string]any, error) {
	if err := inputdiag.UTF8(output); err != nil {
		return nil, fmt.Errorf("plan target did not return valid JSON: %w", err)
	}
	out := bytes.TrimSpace(output)
	if len(out) == 0 {
		return nil, errors.New("plan target returned empty output")
	}
	var payload map[string]any
	if err := json.Unmarshal(out, &payload); err != nil {
		return nil, fmt.Errorf("plan target did not return valid JSON: %w", err)
	}
	if payload == nil || payload["ok"] != true {
		return nil, errors.New("plan target did not return a successful preview")
	}
	if cmd == "automation" {
		steps, _ := payload["steps"].([]any)
		if payload["mode"] != "dry-run" || len(steps) == 0 || countObjects(steps) != len(steps) {
			return nil, errors.New("plan target did not return an automation dry run with steps")
		}
	} else {
		action := cmd
		if cmd == "out" {
			action = "out.set"
		}
		if payload["dryRun"] != true || payload["action"] != action {
			return nil, fmt.Errorf("plan target did not return a dry run for %s", action)
		}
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
