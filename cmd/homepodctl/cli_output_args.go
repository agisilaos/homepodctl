package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/agisilaos/homepodctl/internal/music"
)

func writeJSON(v any) {
	enc := json.NewEncoder(checkedOutput{os.Stdout})
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		die(fmt.Errorf("encode stdout JSON: %w", err))
	}
}

type actionResult struct {
	OK                 bool              `json:"ok"`
	Action             string            `json:"action"`
	DryRun             bool              `json:"dryRun,omitempty"`
	Backend            string            `json:"backend,omitempty"`
	Rooms              []string          `json:"rooms,omitempty"`
	Playlist           string            `json:"playlist,omitempty"`
	PlaylistID         string            `json:"playlistId,omitempty"`
	Shortcut           string            `json:"shortcut,omitempty"`
	Volume             *int              `json:"volume,omitempty"`
	Shuffle            *bool             `json:"shuffle,omitempty"`
	Confirmation       string            `json:"confirmation,omitempty"`
	ConfirmationReason string            `json:"confirmationReason,omitempty"`
	NowPlaying         *music.NowPlaying `json:"nowPlaying,omitempty"`
}

type outputOptions struct {
	JSON   bool
	Plain  bool
	DryRun bool
}

func parseOutputFlags(flags parsedArgs) (bool, bool, error) {
	jsonOut, _, err := flags.boolStrict("json")
	if err != nil {
		return false, false, err
	}
	plainOut, _, err := flags.boolStrict("plain")
	if err != nil {
		return false, false, err
	}
	return jsonOut, plainOut, nil
}

func parseOutputOptions(flags parsedArgs) (outputOptions, error) {
	jsonOut, plainOut, err := parseOutputFlags(flags)
	if err != nil {
		return outputOptions{}, err
	}
	dryRun, _, err := flags.boolStrict("dry-run")
	if err != nil {
		return outputOptions{}, err
	}
	return outputOptions{
		JSON:   jsonOut,
		Plain:  plainOut,
		DryRun: dryRun,
	}, nil
}

func writeActionOutput(action string, jsonOut bool, plainOut bool, out actionResult) {
	if jsonOut {
		out.OK = true
		out.Action = action
		writeJSON(out)
		return
	}
	switch out.Confirmation {
	case "unconfirmed":
		fmt.Fprintf(os.Stderr, "Playback accepted but unconfirmed. %s. Check homepodctl status before retrying.\n", out.ConfirmationReason)
	case "confirmed":
		if !quiet && !plainOut {
			message := "Music confirmed playlist playback"
			if len(out.Rooms) > 0 {
				message += " and selected outputs"
			}
			fmt.Fprintln(checkedOutput{os.Stdout}, message+".")
		}
	}
	if out.NowPlaying != nil {
		if quiet && !plainOut {
			return
		}
		if plainOut {
			printNowPlayingPlain(*out.NowPlaying)
		} else {
			printNowPlaying(*out.NowPlaying)
		}
		return
	}
	if out.DryRun {
		if quiet {
			return
		}
		w := checkedOutput{os.Stdout}
		fmt.Fprintf(w, "dry-run action=%s backend=%s rooms=%s", action, out.Backend, formatRoomList(out.Rooms))
		writePreviewTargets(w, out.Playlist, out.PlaylistID, out.Shortcut)
		if out.Volume != nil {
			fmt.Fprintf(w, " volume=%d", *out.Volume)
		}
		if out.Shuffle != nil {
			fmt.Fprintf(w, " shuffle=%t", *out.Shuffle)
		}
		fmt.Fprintln(w)
	}
}

func formatRoomList(rooms []string) string {
	return "[" + strings.Join(quotedRoomNames(rooms), ", ") + "]"
}

func quotedRoomNames(names []string) []string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = strconv.Quote(name)
	}
	return quoted
}

func writePreviewTargets(w checkedOutput, playlist, playlistID, shortcut string) {
	if playlist != "" {
		fmt.Fprintf(w, " playlist=%q", playlist)
	}
	if playlistID != "" {
		fmt.Fprintf(w, " playlist_id=%q", playlistID)
	}
	if shortcut != "" {
		fmt.Fprintf(w, " shortcut=%q", shortcut)
	}
}

type parsedArgs struct {
	kv map[string][]string
}

func (p parsedArgs) has(key string) bool {
	v := p.strings(key)
	return len(v) > 0
}

func (p parsedArgs) strings(key string) []string {
	if p.kv == nil {
		return nil
	}
	return p.kv[key]
}

func (p parsedArgs) string(key string) string {
	v := p.strings(key)
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

func (p parsedArgs) intStrict(key string) (int, bool, error) {
	return p.intStrictBase(key, 10)
}

func (p parsedArgs) intStrictBase(key string, base int) (int, bool, error) {
	if !p.has(key) {
		return 0, false, nil
	}
	s := strings.TrimSpace(p.string(key))
	if s == "" {
		return 0, true, usageErrf("--%s requires a value", key)
	}
	n, err := strconv.ParseInt(s, base, strconv.IntSize)
	if err != nil {
		return 0, true, usageErrf("invalid --%s %q", key, s)
	}
	return int(n), true, nil
}

func (p parsedArgs) bool(key string) (bool, bool) {
	v := p.strings(key)
	if len(v) == 0 {
		return false, false
	}
	return flagBoolValue(v[len(v)-1])
}

func flagBoolValue(value string) (bool, bool) {
	s := strings.TrimSpace(value)
	if s == "" {
		return true, true
	}
	return parseBoolWord(s)
}

func parseBoolWord(value string) (bool, bool) {
	return decodeBool(value, false)
}

var booleanWords = map[string]bool{
	"true": true, "1": true, "yes": true, "y": true, "on": true,
	"false": false, "0": false, "no": false, "n": false, "off": false,
}

// Short words are a legacy attached-value syntax. They must not cause a
// following positional such as the playlist "f" to be consumed as a boolean.
func decodeBool(value string, allowShort bool) (bool, bool) {
	word := strings.ToLower(strings.TrimSpace(value))
	if allowShort && (word == "t" || word == "f") {
		return word == "t", true
	}
	b, ok := booleanWords[word]
	return b, ok
}

func (p parsedArgs) boolStrict(key string) (bool, bool, error) {
	if !p.has(key) {
		return false, false, nil
	}
	b, ok := p.bool(key)
	if ok {
		return b, true, nil
	}
	return false, true, usageErrf("invalid --%s %q (expected true/false)", key, p.string(key))
}

func (p parsedArgs) boolDefault(key string, def bool) bool {
	b, ok := p.bool(key)
	if !ok {
		return def
	}
	return b
}
