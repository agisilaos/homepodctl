package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/agisilaos/homepodctl/internal/native"
)

const completionUsage = "usage: homepodctl completion <bash|zsh|fish>\n       homepodctl completion install <bash|zsh|fish> [--path <file-or-dir>]"

func cmdCompletion(args []string) {
	if len(args) == 0 {
		die(usageErrf(completionUsage))
	}
	if args[0] == "install" {
		cmdCompletionInstall(args[1:])
		return
	}
	_, pos, err := parseArgs("completion", args)
	if err != nil {
		die(err)
	}
	args = pos
	if len(args) != 1 {
		die(usageErrf(completionUsage))
	}
	shell := strings.ToLower(strings.TrimSpace(args[0]))
	script, err := completionScript(shell)
	if err != nil {
		die(err)
	}
	fmt.Fprint(checkedOutput{os.Stdout}, script)
}

func cmdCompletionInstall(args []string) {
	flags, pos, err := parseArgs("completion install", args)
	if err != nil {
		die(err)
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		die(usageErrf("usage: homepodctl completion install <bash|zsh|fish> [--path <file-or-dir>]"))
	}
	shell := strings.ToLower(strings.TrimSpace(pos[0]))
	path := strings.TrimSpace(flags.string("path"))
	installedPath, err := installCompletion(shell, path)
	if err != nil {
		die(err)
	}
	if !quiet {
		fmt.Fprintf(checkedOutput{os.Stdout}, "Installed %s completion: %s\n", shell, installedPath)
	}
}

// Keep the order used in generated shell suggestions.
var completionTargets = []struct{ shell, path string }{
	{"bash", ".local/share/bash-completion/completions/homepodctl"},
	{"zsh", ".zsh/completions/_homepodctl"},
	{"fish", ".config/fish/completions/homepodctl.fish"},
}

func completionShells() []string {
	names := make([]string, len(completionTargets))
	for i, target := range completionTargets {
		names[i] = target.shell
	}
	return names
}

func completionInstallPath(shell string, override string) (string, error) {
	var relative string
	for _, target := range completionTargets {
		if target.shell == shell {
			relative = target.path
			break
		}
	}
	if relative == "" {
		return "", unknownCompletionShell(shell)
	}
	target := strings.TrimSpace(override)
	if target == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory for %s completion: %w", shell, err)
		}
		return filepath.Join(home, relative), nil
	}

	// filepath.Join cleans trailing separators during tilde expansion. Preserve
	// the explicit directory request even for an existing regular file.
	directory := strings.HasSuffix(target, string(os.PathSeparator))
	target = expandHomePath(target)
	name := filepath.Base(relative)
	if directory {
		return filepath.Join(target, name), nil
	}
	info, err := os.Stat(target)
	if err == nil && info.IsDir() {
		return filepath.Join(target, name), nil
	}
	if os.IsNotExist(err) && filepath.Ext(target) == "" && filepath.Base(target) != name {
		return filepath.Join(target, name), nil
	}
	return target, nil
}

func unknownCompletionShell(shell string) error {
	return usageErrf("unknown shell %q (expected bash, zsh, or fish)", shell)
}

func installCompletion(shell string, override string) (string, error) {
	target, err := completionInstallPath(shell, override)
	if err != nil {
		return "", err
	}
	script, err := completionScript(shell)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", fmt.Errorf("create completion directory: %w", err)
	}
	if err := os.WriteFile(target, []byte(script), 0o644); err != nil {
		return "", fmt.Errorf("write completion: %w", err)
	}
	return target, nil
}

func expandHomePath(path string) string {
	suffix, ok := strings.CutPrefix(path, "~"+string(os.PathSeparator))
	if !ok && path != "~" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, suffix)
}

type completionValues struct {
	aliases   []string
	rooms     []string
	playlists []string
}

func completionData(cfg *native.Config) completionValues {
	aliasSet := map[string]bool{}
	roomSet := map[string]bool{}
	playlistSet := map[string]bool{}
	if cfg == nil {
		return completionValues{}
	}
	for name, a := range cfg.Aliases {
		if strings.TrimSpace(name) != "" {
			aliasSet[name] = true
		}
		for _, room := range a.Rooms {
			room = strings.TrimSpace(room)
			if room != "" {
				roomSet[room] = true
			}
		}
		playlist := strings.TrimSpace(a.Playlist)
		if playlist != "" {
			playlistSet[playlist] = true
		}
	}
	for _, room := range cfg.Defaults.Rooms {
		room = strings.TrimSpace(room)
		if room != "" {
			roomSet[room] = true
		}
	}
	for room := range cfg.Native.Playlists {
		if strings.TrimSpace(room) != "" {
			roomSet[room] = true
		}
		for playlist := range cfg.Native.Playlists[room] {
			playlist = strings.TrimSpace(playlist)
			if playlist != "" {
				playlistSet[playlist] = true
			}
		}
	}
	for room := range cfg.Native.VolumeShortcuts {
		if strings.TrimSpace(room) != "" {
			roomSet[room] = true
		}
	}
	return completionValues{
		aliases:   sortedKeys(aliasSet),
		rooms:     sortedKeys(roomSet),
		playlists: sortedKeys(playlistSet),
	}
}

func validateCompletionCandidates(kind string, candidates []string) error {
	for _, candidate := range candidates {
		if strings.ContainsRune(candidate, '\x00') {
			return fmt.Errorf("%s completion candidate %q contains a NUL byte", kind, candidate)
		}
	}
	return nil
}

func validateFishCompletionCandidates(kind string, candidates []string) error {
	for _, candidate := range candidates {
		if strings.ContainsRune(candidate, '\t') {
			return fmt.Errorf("%s completion candidate %q contains a tab, which Fish reserves for descriptions", kind, candidate)
		}
	}
	return nil
}

func (values completionValues) validateWith(check func(string, []string) error) error {
	if err := check("alias", values.aliases); err != nil {
		return err
	}
	if err := check("room", values.rooms); err != nil {
		return err
	}
	return check("playlist", values.playlists)
}

func completionScript(shell string) (string, error) {
	cfg, err := native.LoadConfigOptional()
	if err != nil {
		return "", err
	}
	return renderCompletion(shell, completionData(cfg))
}

func renderCompletion(shell string, values completionValues) (string, error) {
	if err := values.validateWith(validateCompletionCandidates); err != nil {
		return "", err
	}

	switch shell {
	case "bash":
		return renderBashCompletion(values), nil
	case "zsh":
		return renderZshCompletion(values), nil
	case "fish":
		if err := values.validateWith(validateFishCompletionCandidates); err != nil {
			return "", err
		}
		return renderFishCompletion(values), nil
	default:
		return "", unknownCompletionShell(shell)
	}
}

// Write quoted words directly into the array without a second slice of strings.
func quotedWords(values []string, escape func(string) string) string {
	var b strings.Builder
	size := 0
	for _, value := range values {
		size += len(value) + 3
	}
	b.Grow(size)
	for i, value := range values {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte('\'')
		b.WriteString(escape(value))
		b.WriteByte('\'')
	}
	return b.String()
}

func escapeShellWord(value string) string {
	return strings.ReplaceAll(value, "'", `'\''`)
}

func shellStringLiteral(value string) string { return "'" + escapeShellWord(value) + "'" }

// shellArrayLiteral encodes words for Bash and Zsh using single quotes.
func shellArrayLiteral(values []string) string { return quotedWords(values, escapeShellWord) }

func escapeFishWord(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	return strings.ReplaceAll(value, `'`, `\'`)
}

func fishStringLiteral(value string) string   { return "'" + escapeFishWord(value) + "'" }
func fishArrayLiteral(values []string) string { return quotedWords(values, escapeFishWord) }

func appendFishCompletion(fish *strings.Builder, condition string, values []string) {
	if len(values) == 0 {
		return
	}
	fish.WriteString("complete -c homepodctl -n ")
	fish.WriteString(fishStringLiteral(condition))
	fish.WriteString(" -a ")
	// Quote both the static arguments and the expression that complete -a
	// evaluates later. NUL framing preserves newlines in returned candidates.
	fish.WriteString(fishStringLiteral("(_homepodctl_candidates " + fishArrayLiteral(values) + " | string split0)"))
	fish.WriteByte('\n')
}
