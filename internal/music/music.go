package music

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type AirPlayDevice struct {
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	Available      bool   `json:"available"`
	Selected       bool   `json:"selected"`
	Active         bool   `json:"active"`
	Volume         int    `json:"volume"`
	NetworkAddress string `json:"networkAddress,omitempty"`
	PersistentID   string `json:"persistentID,omitempty"`
}

type UserPlaylist struct {
	PersistentID string `json:"persistentID"`
	Name         string `json:"name"`
	Smart        bool   `json:"smart"`
	Genius       bool   `json:"genius"`
}

type NowPlaying struct {
	PlayerState     string          `json:"playerState"`
	PlayerPositionS float64         `json:"playerPositionSeconds"`
	ShuffleEnabled  bool            `json:"shuffleEnabled"`
	SongRepeat      string          `json:"songRepeat"`
	PlaylistName    string          `json:"playlistName,omitempty"`
	PlaylistID      string          `json:"playlistPersistentID,omitempty"`
	Track           NowPlayingTrack `json:"track"`
	Outputs         []AirPlayDevice `json:"outputs"`
}

// PlaybackSnapshot is the complete Music.app view needed by interactive
// clients. NowPlaying.Outputs contains only selected devices; Devices retains
// every AirPlay device so callers can also show availability and activity.
type PlaybackSnapshot struct {
	NowPlaying NowPlaying
	Devices    []AirPlayDevice
}

type NowPlayingTrack struct {
	Name         string  `json:"name,omitempty"`
	Artist       string  `json:"artist,omitempty"`
	Album        string  `json:"album,omitempty"`
	DurationS    float64 `json:"durationSeconds"`
	PersistentID string  `json:"persistentID,omitempty"`
}

type ScriptError struct {
	Uncertain bool
	Err       error
	Output    string
}

var (
	runAppleScriptExec = func(ctx context.Context, script string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "osascript")
		cmd.Stdin = strings.NewReader(script)
		return cmd.CombinedOutput()
	}
	sleepWithContextFn = sleepWithContext
)

func (e *ScriptError) Error() string {
	backend := "osascript"
	if _, ok := e.Err.(playlistReadError); ok {
		backend = "Music playlist read"
	}
	message := fmt.Sprintf("%s failed: %v: %s", backend, e.Err, e.Output)
	if e.Uncertain {
		message += "; playback outcome is uncertain; inspect playback and routing before retrying"
	}
	return message
}

func (e *ScriptError) Unwrap() error { return e.Err }

func (e *ScriptError) OutcomeUncertain() bool { return e.Uncertain }

func ListAirPlayDevices(ctx context.Context) ([]AirPlayDevice, error) {
	out, err := runAppleScript(ctx, `
tell application "Music"
	set out to ""
	repeat with d in (every AirPlay device)
		set out to out & (name of d) & tab & (kind of d as text) & tab & (available of d as text) & tab & (selected of d as text) & tab & (active of d as text) & tab & (sound volume of d as text) & tab & (network address of d as text) & tab & (persistent ID of d as text) & linefeed
	end repeat
	return out
end tell
`)
	if err != nil {
		return nil, err
	}
	var devices []AirPlayDevice
	for _, line := range splitNonEmptyLines(out) {
		parts := strings.Split(line, "\t")
		for len(parts) < 8 {
			parts = append(parts, "")
		}
		vol, _ := strconv.Atoi(strings.TrimSpace(parts[5]))
		devices = append(devices, AirPlayDevice{
			Name:           strings.TrimSpace(parts[0]),
			Kind:           strings.TrimSpace(parts[1]),
			Available:      parseBool(parts[2]),
			Selected:       parseBool(parts[3]),
			Active:         parseBool(parts[4]),
			Volume:         vol,
			NetworkAddress: strings.TrimSpace(parts[6]),
			PersistentID:   strings.TrimSpace(parts[7]),
		})
	}
	return devices, nil
}

func SetCurrentAirPlayDevices(ctx context.Context, deviceNames []string) error {
	if len(deviceNames) == 0 {
		return nil
	}
	var refs []string
	for _, name := range deviceNames {
		refs = append(refs, fmt.Sprintf(`AirPlay device %s`, quoteAppleScriptString(name)))
	}
	_, err := runAppleScriptMutation(ctx, fmt.Sprintf(`
tell application "Music"
	set current AirPlay devices to {%s}
end tell
`, strings.Join(refs, ", ")))
	return err
}

func SetAirPlayDeviceVolume(ctx context.Context, deviceName string, volume int) error {
	if volume < 0 || volume > 100 {
		return fmt.Errorf("volume must be 0-100")
	}
	_, err := runAppleScriptMutation(ctx, fmt.Sprintf(`
tell application "Music"
	set sound volume of (AirPlay device %s) to %d
end tell
`, quoteAppleScriptString(deviceName), volume))
	return err
}

func SetShuffleEnabled(ctx context.Context, enabled bool) error {
	val := "false"
	if enabled {
		val = "true"
	}
	_, err := runAppleScriptMutation(ctx, fmt.Sprintf(`
tell application "Music"
	set shuffle enabled to %s
end tell
`, val))
	return err
}

func PlayUserPlaylistByPersistentID(ctx context.Context, persistentID string) error {
	persistentID = strings.TrimSpace(persistentID)
	if persistentID == "" {
		return fmt.Errorf("persistentID is required")
	}
	_, err := runAppleScriptMutation(ctx, fmt.Sprintf(`
tell application "Music"
	play (some user playlist whose persistent ID is %s)
end tell
`, quoteAppleScriptString(persistentID)))
	return err
}

func FindUserPlaylistNameByPersistentID(ctx context.Context, persistentID string) (string, error) {
	out, err := runAppleScript(ctx, fmt.Sprintf(`
tell application "Music"
	return name of (some user playlist whose persistent ID is %s)
end tell
`, quoteAppleScriptString(persistentID)))
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", fmt.Errorf("playlist not found for id: %q", persistentID)
	}
	return out, nil
}

func Pause(ctx context.Context) error {
	_, err := runAppleScriptMutation(ctx, `
tell application "Music"
	pause
end tell
`)
	return err
}

func PlayPause(ctx context.Context) error {
	_, err := runAppleScriptMutation(ctx, `
tell application "Music"
	playpause
end tell
`)
	return err
}

func Stop(ctx context.Context) error {
	_, err := runAppleScriptMutation(ctx, `
tell application "Music"
	stop
end tell
`)
	return err
}

func NextTrack(ctx context.Context) error {
	_, err := runAppleScriptMutation(ctx, `
tell application "Music"
	next track
end tell
`)
	return err
}

func PreviousTrack(ctx context.Context) error {
	_, err := runAppleScriptMutation(ctx, `
tell application "Music"
	previous track
end tell
`)
	return err
}

func getNowPlayingDetails(ctx context.Context) (NowPlaying, error) {
	out, err := runAppleScript(ctx, `
tell application "Music"
	set ps to (player state as text)
	set pos to (player position as text)
	set sh to (shuffle enabled as text)
	set rep to (song repeat as text)
	set pName to ""
	set pID to ""
	set tName to ""
	set tArtist to ""
	set tAlbum to ""
	set tDur to "0"
	set tPID to ""
	try
		set pName to (name of current playlist as text)
		set pID to (persistent ID of current playlist as text)
	end try
	try
		set tName to (name of current track as text)
		set tArtist to (artist of current track as text)
		set tAlbum to (album of current track as text)
		set tDur to (duration of current track as text)
		set tPID to (persistent ID of current track as text)
	end try
	return ps & tab & pos & tab & sh & tab & rep & tab & pName & tab & pID & tab & tName & tab & tArtist & tab & tAlbum & tab & tDur & tab & tPID
end tell
`)
	if err != nil {
		return NowPlaying{}, err
	}
	parts := strings.Split(strings.TrimSpace(out), "\t")
	for len(parts) < 11 {
		parts = append(parts, "")
	}
	np := NowPlaying{
		PlayerState:     strings.TrimSpace(parts[0]),
		PlayerPositionS: parseFloatLoose(parts[1]),
		ShuffleEnabled:  parseBool(parts[2]),
		SongRepeat:      strings.TrimSpace(parts[3]),
		PlaylistName:    strings.TrimSpace(parts[4]),
		PlaylistID:      strings.TrimSpace(parts[5]),
		Track: NowPlayingTrack{
			Name:         strings.TrimSpace(parts[6]),
			Artist:       strings.TrimSpace(parts[7]),
			Album:        strings.TrimSpace(parts[8]),
			DurationS:    parseFloatLoose(parts[9]),
			PersistentID: strings.TrimSpace(parts[10]),
		},
	}

	return np, nil
}

func selectedOutputs(devices []AirPlayDevice) []AirPlayDevice {
	var outputs []AirPlayDevice
	for _, device := range devices {
		if device.Selected {
			outputs = append(outputs, device)
		}
	}
	return outputs
}

// GetPlaybackSnapshot requires both player metadata and complete device state.
// Unlike GetNowPlaying, it reports device-enumeration failures so an
// interactive client cannot present a partial route as current state.
func GetPlaybackSnapshot(ctx context.Context) (PlaybackSnapshot, error) {
	nowPlaying, err := getNowPlayingDetails(ctx)
	if err != nil {
		return PlaybackSnapshot{}, err
	}
	devices, err := ListAirPlayDevices(ctx)
	if err != nil {
		return PlaybackSnapshot{NowPlaying: nowPlaying}, err
	}
	nowPlaying.Outputs = selectedOutputs(devices)
	return PlaybackSnapshot{NowPlaying: nowPlaying, Devices: devices}, nil
}

func GetNowPlaying(ctx context.Context) (NowPlaying, error) {
	nowPlaying, err := getNowPlayingDetails(ctx)
	if err != nil {
		return NowPlaying{}, err
	}
	devices, err := ListAirPlayDevices(ctx)
	if err == nil {
		nowPlaying.Outputs = selectedOutputs(devices)
	}
	return nowPlaying, nil
}

// Mutations are dispatched once: an AppleEvent timeout does not prove no effect.
func runAppleScriptMutation(ctx context.Context, script string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	out, err := runAppleScriptExec(ctx, script)
	if err == nil {
		return string(out), nil
	}
	var launchErr *exec.Error
	var pathErr *os.PathError
	return "", &ScriptError{Err: err, Output: strings.TrimSpace(string(out)), Uncertain: !errors.As(err, &launchErr) && !errors.As(err, &pathErr)}
}

func runAppleScript(ctx context.Context, script string) (string, error) {
	out, err := runMusicRead(ctx, func(ctx context.Context) ([]byte, error) { return runAppleScriptExec(ctx, script) })
	return string(out), err
}

func runMusicRead(ctx context.Context, read func(context.Context) ([]byte, error)) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		out, err := read(ctx)
		if err == nil {
			return out, nil
		}
		trimmed := strings.TrimSpace(string(out))
		lastErr = &ScriptError{Err: err, Output: trimmed}
		if !shouldRetryAppleScript(err, trimmed) || attempt == 2 {
			return nil, lastErr
		}
		if err := sleepWithContextFn(ctx, retryBackoff(attempt)); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func shouldRetryAppleScript(err error, output string) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	msg := strings.ToLower(strings.TrimSpace(output))
	if msg == "" {
		var exitErr *exec.ExitError
		return errors.As(err, &exitErr)
	}
	transientMarkers := []string{
		"connection is invalid",
		"appleevent timed out",
		"event timed out",
		"timed out",
		"resource busy",
		"busy",
		"(-1712)",
	}
	for _, marker := range transientMarkers {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func retryBackoff(attempt int) time.Duration {
	switch attempt {
	case 0:
		return 150 * time.Millisecond
	default:
		return 400 * time.Millisecond
	}
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func escapeAppleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func quoteAppleScriptString(s string) string {
	return `"` + escapeAppleScriptString(s) + `"`
}

func parseBool(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "1":
		return true
	default:
		return false
	}
}

func splitNonEmptyLines(s string) []string {
	raw := strings.Split(s, "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

func parseFloatLoose(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	// Handle locales that use comma as decimal separator (e.g. "264,0").
	s = strings.ReplaceAll(s, ",", ".")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}
