package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
)

type jsonErrorResponse struct {
	OK    bool             `json:"ok"`
	Error jsonErrorPayload `json:"error"`
}

type jsonErrorPayload struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	ExitCode int    `json:"exitCode"`
}

type cliFatal struct {
	err error
}

type cliExit struct {
	code int
}

func die(err error) {
	panic(cliFatal{err: err})
}

func exitCode(code int) {
	panic(cliExit{code: code})
}

func emitAndExit(err error) {
	code := classifyExitCode(err)
	if verbose {
		fmt.Fprintf(os.Stderr, "debug: exit_code=%d error_type=%T\n", code, err)
	}
	if jsonErrorOut {
		enc := json.NewEncoder(os.Stderr)
		enc.SetIndent("", "  ")
		_ = enc.Encode(jsonErrorResponse{
			OK: false,
			Error: jsonErrorPayload{
				Code:     classifyErrorCode(err),
				Message:  formatError(err),
				ExitCode: code,
			},
		})
		os.Exit(code)
	}
	fmt.Fprintln(os.Stderr, "error:", formatError(err))
	os.Exit(code)
}

// Detect output intent even when argument validation will fail. Unknown options
// own no following value; known options use exactly the command parser's rules.
func wantsJSONErrors(args []string) bool {
	// A prefix is only a reason to run the full parser. A value or a
	// literal suffix that looks like a flag must not decide output mode.
	if !slices.ContainsFunc(args, func(arg string) bool {
		return strings.HasPrefix(arg, "--json") || strings.HasPrefix(arg, "-json")
	}) {
		return false
	}
	jsonOut := false
	for i := 0; i < len(args); {
		arg := args[i]
		if arg == "--" {
			return jsonOut
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			command, tail := commandLeaf(arg, args[i+1:])
			if command == "plan" {
				jsonOut, _, _ = scanPlanArgs(tail, jsonOut, true)
				return jsonOut
			}
			return commandJSONErrors(flagsForCommand(command), tail, jsonOut)
		}
		token, err := readErrorModeFlag(commandFlagSpec{}, args[i:])
		jsonOut = errorModeFromFlag(token, err, jsonOut)
		i += token.count
	}
	return jsonOut
}

func commandJSONErrors(spec commandFlagSpec, args []string, jsonOut bool) bool {
	for i := 0; i < len(args); {
		arg := args[i]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			if spec.literalTail {
				break
			}
			i++
			continue
		}
		token, err := readErrorModeFlag(spec, args[i:])
		jsonOut = errorModeFromFlag(token, err, jsonOut)
		i += token.count
	}
	return jsonOut
}

var jsonOnlyFlags = map[string]flagKind{"json": boolFlag}

func readErrorModeFlag(spec commandFlagSpec, args []string) (flagToken, error) {
	// Even an unsupported --json can request a machine-readable usage error.
	if _, supported := spec.flags["json"]; !supported {
		name, _, _ := strings.Cut(args[0], "=")
		if name == "--json" || (spec.legacySyntax && name == "-json") {
			spec.flags = jsonOnlyFlags
		}
	}
	return readFlag(spec, args)
}

func errorModeFromFlag(token flagToken, err error, previous bool) bool {
	if token.name != "json" {
		return previous
	}
	if err != nil {
		return false
	}
	value, ok := flagBoolValue(token.value)
	return ok && value
}

func outcomeUncertain(err error) bool {
	var outcome interface{ OutcomeUncertain() bool }
	return errors.As(err, &outcome) && outcome.OutcomeUncertain()
}

func classifyErrorCode(err error) string {
	if outcomeUncertain(err) {
		return "OUTCOME_UNCERTAIN"
	}
	var autoValErr *automationValidationError
	if errors.As(err, &autoValErr) {
		return "AUTOMATION_VALIDATION_ERROR"
	}
	switch classifyExitCode(err) {
	case exitUsage:
		return "USAGE_ERROR"
	case exitConfig:
		return "CONFIG_ERROR"
	case exitBackend:
		return "BACKEND_ERROR"
	default:
		return "GENERIC_ERROR"
	}
}

func formatError(err error) string {
	if outcomeUncertain(err) {
		return formatUncertainOutcome(err, verbose)
	}
	if verbose {
		return err.Error()
	}
	var scriptErr *music.ScriptError
	if errors.As(err, &scriptErr) {
		if msg := friendlyScriptError(scriptErr.Output); msg != "" {
			return msg
		}
		return "backend command failed (Music/AppleScript). Re-run with --verbose for details."
	}
	var shortcutErr *native.ShortcutError
	if errors.As(err, &shortcutErr) {
		return "backend command failed (Shortcuts). Re-run with --verbose for details."
	}
	return err.Error()
}

func friendlyScriptError(output string) string {
	o := strings.ToLower(output)
	switch {
	case automationDenied(o):
		return "Music automation is not permitted. Grant Automation permission to your terminal/binary in System Settings."
	case appleEventTimedOut(o):
		return "Music timed out. Check that Music is responding with `homepodctl status`."
	case musicUnreachable(o):
		return "Could not connect to Music app. Open Music and retry. Use --verbose for backend details."
	case strings.Contains(o, "airplay device"):
		return "AirPlay device lookup failed. Run `homepodctl devices` and use the exact room name."
	case strings.Contains(o, "user playlist") && (strings.Contains(o, "can't get") || strings.Contains(o, "can’t get") || strings.Contains(o, "cannot get")):
		return "Playlist lookup failed. Run `homepodctl playlists` to find an available playlist, or `homepodctl setup --choose` to update your default."
	default:
		return ""
	}
}

func automationDenied(lower string) bool {
	return strings.Contains(lower, "not authorised") || strings.Contains(lower, "not authorized") || strings.Contains(lower, "not permitted")
}

func appleEventTimedOut(lower string) bool {
	return strings.Contains(lower, "(-1712)") || strings.Contains(lower, "appleevent timed out")
}

func musicUnreachable(lower string) bool {
	lower = strings.ReplaceAll(lower, "’", "'")
	return strings.Contains(lower, "connection invalid") || strings.Contains(lower, "can't get application \"music\"") ||
		strings.Contains(lower, "cannot get application \"music\"") || strings.Contains(lower, "application isn't running")
}

type usageError struct {
	msg string
}

func (e *usageError) Error() string { return e.msg }

func usageErrf(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

type automationValidationError struct {
	msg string
}

func (e *automationValidationError) Error() string { return e.msg }

func automationValidationErrf(format string, args ...any) error {
	return &automationValidationError{msg: fmt.Sprintf(format, args...)}
}

func classifyExitCode(err error) int {
	var output *stdoutError
	if errors.As(err, &output) {
		return output.code
	}
	if err == nil {
		return 0
	}
	var ue *usageError
	if errors.As(err, &ue) {
		return exitUsage
	}
	var cfgErr *native.ConfigError
	if errors.As(err, &cfgErr) {
		return exitConfig
	}
	var autoValErr *automationValidationError
	if errors.As(err, &autoValErr) {
		return exitConfig
	}
	var scriptErr *music.ScriptError
	if errors.As(err, &scriptErr) {
		return exitBackend
	}
	var shortcutErr *native.ShortcutError
	if errors.As(err, &shortcutErr) {
		return exitBackend
	}
	return exitGeneric
}

func debugf(format string, args ...any) {
	if !verbose {
		return
	}
	fmt.Fprintf(os.Stderr, "debug: "+format+"\n", args...)
}

func envTruthy(v string) bool {
	value, ok := parseBoolWord(v)
	return ok && value
}

func formatUncertainOutcome(err error, verboseOutput bool) string {
	if verboseOutput {
		return err.Error()
	}
	return "Playback or Shortcut outcome is uncertain. Inspect playback and the target room before retrying; no automatic retry was attempted."
}
