package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/agisilaos/homepodctl/internal/native"
	"github.com/charmbracelet/x/term"
)

func printNowPlaying(np music.NowPlaying) {
	pos := formatClock(np.PlayerPositionS)
	dur := ""
	if np.Track.DurationS > 0 {
		dur = "/" + formatClock(np.Track.DurationS)
	}
	sh := "off"
	if np.ShuffleEnabled {
		sh = "on"
	}
	fmt.Fprintf(checkedOutput{os.Stdout}, "state=%s pos=%s%s shuffle=%s repeat=%s\n", textCell(np.PlayerState), pos, dur, sh, textCell(np.SongRepeat))
	if np.PlaylistName != "" {
		fmt.Fprintf(checkedOutput{os.Stdout}, "playlist=%q\n", np.PlaylistName)
	}
	if np.Track.Name != "" {
		fmt.Fprintf(checkedOutput{os.Stdout}, "track=%q artist=%q album=%q\n", np.Track.Name, np.Track.Artist, np.Track.Album)
	}
	if len(np.Outputs) > 0 {
		var parts []string
		for _, o := range np.Outputs {
			parts = append(parts, outputWithVolume(o.Name, o.Volume))
		}
		fmt.Fprintf(checkedOutput{os.Stdout}, "outputs=%s\n", strings.Join(parts, ", "))
	}
}

func printNowPlayingPlain(np music.NowPlaying) {
	var outputNames []string
	for _, o := range np.Outputs {
		outputNames = append(outputNames, textCell(o.Name))
	}
	fmt.Fprintf(checkedOutput{os.Stdout}, "%s\t%s\t%s\t%s\t%s\t%s\n",
		textCell(np.PlayerState),
		textCell(np.Track.Name),
		textCell(np.Track.Artist),
		textCell(np.Track.Album),
		textCell(np.PlaylistName),
		strings.Join(outputNames, ","),
	)
}

func clockSeconds(value float64) float64 {
	if math.IsNaN(value) || value < 0 || value >= float64(math.MaxInt) {
		return 0
	}
	return value
}

func formatClock(seconds float64) string {
	s := int(clockSeconds(seconds) + 0.5)
	h := s / 3600
	m := (s % 3600) / 60
	sec := s % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

func choosePlaylist(matches []music.UserPlaylist, allowPrompt bool) (music.UserPlaylist, error) {
	if len(matches) == 1 {
		return matches[0], nil
	}
	if !allowPrompt {
		return music.UserPlaylist{}, usageErrf("multiple playlists match; non-interactive mode cannot prompt (use --playlist-id or remove --no-input)")
	}
	if !term.IsTerminal(os.Stdin.Fd()) {
		return music.UserPlaylist{}, usageErrf("multiple playlists match; --choose requires interactive stdin (use --playlist-id or omit --choose)")
	}
	return promptPlaylist(matches, os.Stdin, os.Stderr)
}

func promptPlaylist(matches []music.UserPlaylist, in io.Reader, out io.Writer) (music.UserPlaylist, error) {
	var menu strings.Builder
	fmt.Fprintln(&menu, "Multiple playlists match. Choose one:")
	for i, p := range matches {
		fmt.Fprintf(&menu, "  %d) %s\t%s\n", i+1, tuiText(p.PersistentID), tuiText(p.Name))
	}
	menu.WriteString("Enter number: ")
	if _, err := io.WriteString(strictOutput{out}, menu.String()); err != nil {
		return music.UserPlaylist{}, fmt.Errorf("display playlist choices: %w", err)
	}
	var n int
	if _, err := fmt.Fscan(in, &n); err != nil {
		return music.UserPlaylist{}, fmt.Errorf("read selection: %w", err)
	}
	if n < 1 || n > len(matches) {
		return music.UserPlaylist{}, fmt.Errorf("invalid selection %d", n)
	}
	return matches[n-1], nil
}

func printDevicesTable(w io.Writer, devs []music.AirPlayDevice, plain bool) error {
	tw := tabwriter.NewWriter(strictOutput{w}, 0, 0, 2, ' ', 0)
	if !plain {
		if _, err := fmt.Fprintln(tw, "NAME\tKIND\tAVAILABLE\tSELECTED\tVOLUME"); err != nil {
			return err
		}
	}
	for _, d := range devs {
		kind := d.Kind
		if kind == "" {
			kind = "unknown"
		}
		if _, err := fmt.Fprintf(tw, "%s\t%s\t%t\t%t\t%d\n", tableCell(d.Name), tableCell(kind), d.Available, d.Selected, d.Volume); err != nil {
			return err
		}
	}
	return tw.Flush()
}

type aliasRow struct {
	Name              string   `json:"name"`
	Backend           string   `json:"backend"`
	Rooms             []string `json:"rooms"`
	Target            string   `json:"target"`
	PlaylistID        string   `json:"playlistId,omitempty"`
	InvalidPlaylistID bool     `json:"invalidPlaylistId,omitempty"`
}

func buildAliasRows(cfg *native.Config) []aliasRow {
	names := make([]string, 0, len(cfg.Aliases))
	for name := range cfg.Aliases {
		names = append(names, name)
	}
	sort.Strings(names)

	rows := make([]aliasRow, 0, len(names))
	for _, name := range names {
		a := cfg.Aliases[name]
		backend, rooms := aliasDestination(a, cfg.Defaults)
		target := a.Playlist
		if target == "" {
			target = a.PlaylistID
		}
		if a.Shortcut != "" {
			target = "shortcut:" + a.Shortcut
		}
		id, err := aliasPlaylistID(a, backend)
		rows = append(rows, aliasRow{
			Name:              name,
			Backend:           backend,
			Rooms:             append([]string(nil), rooms...),
			Target:            target,
			PlaylistID:        id,
			InvalidPlaylistID: err != nil,
		})
	}
	return rows
}

func printAliasesTable(w io.Writer, rows []aliasRow, plain bool) error {
	tw := tabwriter.NewWriter(strictOutput{w}, 0, 0, 2, ' ', 0)
	if !plain {
		if _, err := fmt.Fprintln(tw, "NAME\tBACKEND\tROOMS\tTARGET"); err != nil {
			return err
		}
	}
	for _, row := range rows {
		target := row.Target
		if !plain && row.InvalidPlaylistID {
			target = "(invalid playlistId)"
		} else if !plain && row.PlaylistID != "" {
			target = row.PlaylistID
		}
		if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", tableCell(row.Name), tableCell(row.Backend), joinCells(row.Rooms, ",", tableCell), tableCell(target)); err != nil {
			return err
		}
	}
	return tw.Flush()
}
