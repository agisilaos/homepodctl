package main

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/agisilaos/homepodctl/internal/music"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	tuiColorMidnight     = "#12151c"
	tuiColorMidnightDeep = "#090b10"
	tuiColorPanel        = "#181d27"
	tuiColorFocus        = "#202b3b"
	tuiColorPending      = "#342b16"
	tuiColorText         = "#f5f6f8"
	tuiColorMuted        = "#a4adba"
	tuiColorDim          = "#737d8b"
	tuiColorMusic        = "#fa2d65"
	tuiColorBlue         = "#55a8e8"
	tuiColorYellow       = "#f0cf4b"
	tuiColorOrange       = "#ec7b39"
	tuiColorGreen        = "#60d394"
)

func (m tuiModel) View() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	height := m.height
	if height <= 0 {
		height = 24
	}
	if width < 48 || height < 14 {
		return m.renderMinimumSize(width, height)
	}
	contentWidth := max(width-4, 1)

	var lines []string
	lines = append(lines, m.renderTitle(width))
	if m.opts.nativeDefault {
		boundary := "! NATIVE DEFAULT · this TUI observes Music/AirPlay only"
		if lipgloss.Width(boundary) > contentWidth {
			boundary = "! NATIVE DEFAULT · Music/AirPlay only"
		}
		lines = append(lines, insetTUILine(m.paint(tuiColorYellow, boundary), 2))
	}
	if m.showHelp {
		lines = append(lines, insetTUILines(m.renderHelp(contentWidth), 2)...)
		lines = append(lines, m.renderStatus(width))
		return m.renderCanvas(lines, width, height)
	}
	if m.snapshot == nil {
		waiting := []string{
			m.paint(tuiColorMuted, "NOW PLAYING"),
			m.strong("Waiting for Music.app…"),
		}
		if m.lastError != "" {
			waiting = append(waiting, m.paint(tuiColorOrange, tuiText(m.lastError)))
		}
		for index := range waiting {
			line := m.paint(tuiColorMusic, "▌") + " " + waiting[index]
			waiting[index] = m.renderSurface(line, contentWidth, tuiColorPanel)
		}
		lines = append(lines, "")
		lines = append(lines, insetTUILines(waiting, 2)...)
		lines = append(lines, "", insetTUILine(m.paint(tuiColorMuted, "ROOMS"), 2), insetTUILine(m.paint(tuiColorDim, "No current device snapshot"), 2))
		lines = append(lines, "", insetTUILine(m.renderNotice(contentWidth), 2), m.renderStatus(width))
		return m.renderCanvas(lines, width, height)
	}

	lines = append(lines, "")
	lines = append(lines, insetTUILines(m.renderNowPlaying(contentWidth), 2)...)
	lines = append(lines, "")
	reservedRows := 2
	if m.pendingEdit {
		reservedRows++
	}
	lines = append(lines, insetTUILines(m.renderRooms(contentWidth, height-len(lines)-reservedRows), 2)...)
	if m.pendingEdit {
		lines = append(lines, insetTUILine(m.renderPending(contentWidth), 2))
	}
	lines = append(lines, insetTUILine(m.renderNotice(contentWidth), 2), m.renderStatus(width))
	return m.renderCanvas(lines, width, height)
}

func (m tuiModel) renderMinimumSize(width, height int) string {
	message := fmt.Sprintf("homepodctl tui needs at least 48×14 (current %d×%d)", width, height)
	return m.renderCanvas([]string{
		m.strong("♪ homepodctl"),
		"",
		m.paint(tuiColorYellow, clipRunes(message, max(width, 1))),
		m.paint(tuiColorMuted, "Resize the terminal or press q to quit."),
	}, max(width, 1), max(height, 1))
}

func (m tuiModel) connecting() bool {
	return m.snapshot == nil && m.refreshing && m.lastError == ""
}

func (m tuiModel) renderTitle(width int) string {
	left := "  " + m.musicMark() + " " + m.strong("homepodctl") + " " + m.paint(tuiColorYellow, "PREVIEW")
	state := "AIRPLAY · LIVE"
	color := tuiColorGreen
	switch {
	case m.connecting():
		state, color = "CONNECTING", tuiColorBlue
	case m.snapshot == nil:
		state, color = "DISCONNECTED", tuiColorOrange
	case m.stale:
		state, color = "AIRPLAY · STALE", tuiColorOrange
	case m.confirmation != nil:
		state, color = "CONFIRMING", tuiColorYellow
	case m.refreshing:
		state, color = "AIRPLAY · REFRESHING", tuiColorBlue
	case m.busy:
		state, color = "AIRPLAY · WORKING", tuiColorYellow
	}
	return joinTUISides(left, m.paint(color, "● "+state)+"  ", width)
}

func (m tuiModel) musicMark() string {
	if m.opts.noColor {
		return "♪"
	}
	style := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(tuiColorText)).Background(lipgloss.Color(tuiColorMusic))
	return renderANSIStyle(style, " ♪ ")
}

func (m tuiModel) renderNowPlaying(width int) []string {
	innerWidth := max(width-2, 1)
	now := m.snapshot.NowPlaying
	track := strings.TrimSpace(tuiText(now.Track.Name))
	state := strings.ToUpper(strings.TrimSpace(tuiText(now.PlayerState)))
	if state == "" {
		state = "UNKNOWN"
	}
	if track == "" {
		track = "Untitled"
		if state == "STOPPED" {
			track = "Nothing playing"
		}
	}
	marker, stateColor := "", tuiColorMuted
	switch state {
	case "PLAYING":
		marker, stateColor = "▶ ", tuiColorMusic
	case "PAUSED":
		marker = "Ⅱ "
	case "STOPPED":
		marker = "■ "
	}
	lines := []string{
		m.paint(tuiColorMuted, "NOW PLAYING"),
		joinTUISides(m.strong(clipRunes(track, max(innerWidth-20, 12))), m.paint(stateColor, marker+state), innerWidth),
	}
	meta := nowPlayingMetadata(now, innerWidth)
	if meta != "" {
		lines = append(lines, m.paint(tuiColorMuted, meta))
	}
	lines = append(lines, m.renderProgress(now, innerWidth))
	shuffle := "SHUFFLE OFF"
	if now.ShuffleEnabled {
		shuffle = "SHUFFLE ON"
	}
	repeat := strings.ToUpper(strings.TrimSpace(tuiText(now.SongRepeat)))
	if repeat == "" {
		repeat = "OFF"
	}
	lines = append(lines, m.paint(tuiColorMuted, shuffle+"   REPEAT "+repeat))
	for index := range lines {
		line := m.paint(tuiColorMusic, "▌") + " " + lines[index]
		lines[index] = m.renderSurface(line, width, tuiColorPanel)
	}
	return lines
}

func nowPlayingMetadata(now music.NowPlaying, width int) string {
	artist := strings.TrimSpace(tuiText(now.Track.Artist))
	album := strings.TrimSpace(tuiText(now.Track.Album))
	playlist := strings.TrimSpace(tuiText(now.PlaylistName))
	meta := compactJoin(" · ", artist, album, playlist)
	if lipgloss.Width(meta) <= width || album == "" {
		return clipRunes(meta, width)
	}

	fixedWidth := lipgloss.Width(artist) + lipgloss.Width(playlist)
	separatorWidth := 0
	if artist != "" {
		separatorWidth += 3
	}
	if playlist != "" {
		separatorWidth += 3
	}
	albumWidth := max(width-fixedWidth-separatorWidth, 3)
	return clipRunes(compactJoin(" · ", artist, clipRunes(album, albumWidth), playlist), width)
}

func (m tuiModel) renderProgress(now music.NowPlaying, width int) string {
	elapsed, total := clockSeconds(now.PlayerPositionS), clockSeconds(now.Track.DurationS)
	position := formatClock(elapsed)
	duration := formatClock(total)
	barWidth := max(width-len(position)-len(duration)-4, 10)
	ratio := 0.0
	if total > 0 {
		ratio = min(1, elapsed/total)
	}
	filled := int(math.Round(float64(barWidth) * ratio))
	bar := m.paint(tuiColorMusic, strings.Repeat("━", filled)) + m.paint(tuiColorDim, strings.Repeat("─", barWidth-filled))
	return m.paint(tuiColorMuted, position) + " " + bar + " " + m.paint(tuiColorMuted, duration)
}

func (m tuiModel) renderRooms(width, availableRows int) []string {
	selected := 0
	for _, device := range m.snapshot.Devices {
		if device.Selected {
			selected++
		}
	}
	if len(m.snapshot.Devices) == 0 {
		return []string{m.paint(tuiColorMuted, "ROOMS"), m.paint(tuiColorDim, "No AirPlay Rooms discovered")}
	}
	rowCapacity := min(max(availableRows-2, 1), len(m.snapshot.Devices))
	start := m.focusIndex() - rowCapacity/2
	start = max(0, min(start, len(m.snapshot.Devices)-rowCapacity))
	end := start + rowCapacity
	rangeLabel := ""
	if rowCapacity < len(m.snapshot.Devices) {
		rangeLabel = fmt.Sprintf(" · %d–%d/%d", start+1, end, len(m.snapshot.Devices))
	}
	unit := "OUTPUTS"
	if selected == 1 {
		unit = "OUTPUT"
	}
	heading := joinTUISides(m.paint(tuiColorMuted, "ROOMS"), m.paint(tuiColorBlue, fmt.Sprintf("CURRENT ROUTE · %d %s%s", selected, unit, rangeLabel)), width)
	lines := []string{heading}
	if availableRows >= 3 {
		lines = append(lines, m.renderRoomHeader(width))
	}
	for _, device := range m.snapshot.Devices[start:end] {
		lines = append(lines, m.renderRoom(device, width))
	}
	return lines
}

// Both the column names and the data use the same cell budget. The
// cursor, separators and right-aligned volume occupy twelve cells.
type roomColumns struct{ name, kind, route, audio int }

func roomLayout(width int) roomColumns {
	if width < 64 {
		return roomColumns{max(width-37, 1), 8, 8, 9}
	}
	flex := width - 32
	kind := flex * 4 / 9
	return roomColumns{flex - kind, kind, 9, 11}
}

func (c roomColumns) format(cursor, name, kind, route, audio, volume string) string {
	return strings.Join([]string{
		cursor, fitTUIColumn(clipRunes(name, c.name), c.name),
		fitTUIColumn(clipRunes(kind, c.kind), c.kind),
		fitTUIColumn(route, c.route), fitTUIColumn(audio, c.audio),
		rightTUIColumn(volume, 5),
	}, " ")
}

func (m tuiModel) renderRoomHeader(width int) string {
	return m.paint(tuiColorDim, roomLayout(width).format("  ", "ROOM", "KIND", "ROUTE", "AUDIO", "VOL"))
}

func (m tuiModel) renderRoom(device music.AirPlayDevice, width int) string {
	focused := deviceKey(device) == m.focusKey
	cursor := "  "
	if focused {
		cursor = m.paint(tuiColorBlue, "▌›")
	}
	routeText, routeColor := m.roomRouteState(device)
	audioText, audioColor := roomAudioState(device)
	volume := "—"
	if device.Available {
		volume = fmt.Sprintf("%d%%", device.Volume)
	}
	kind := strings.TrimSpace(tuiText(device.Kind))
	if kind == "" {
		kind = "unknown"
	}
	row := roomLayout(width).format(cursor, tuiText(device.Name), kind, m.paint(routeColor, routeText), m.paint(audioColor, audioText), volume)
	if focused {
		return m.focus(row)
	}
	return row
}

func (m tuiModel) roomRouteState(device music.AirPlayDevice) (string, string) {
	pending := m.pending[deviceKey(device)]
	if m.pendingEdit && pending != device.Selected {
		if pending {
			return "+ ADD", tuiColorYellow
		}
		return "− REMOVE", tuiColorYellow
	}
	if device.Selected {
		return "● ON", tuiColorBlue
	}
	return "− OFF", tuiColorMuted
}

func roomAudioState(device music.AirPlayDevice) (string, string) {
	switch {
	case !device.Available:
		return "! UNAVAIL", tuiColorOrange
	case device.Active:
		return "● PLAYING", tuiColorMusic
	default:
		return "○ IDLE", tuiColorMuted
	}
}

func (m tuiModel) renderPending(width int) string {
	var changes []string
	hasRoom := false
	for _, device := range m.snapshot.Devices {
		pending := m.pending[deviceKey(device)]
		hasRoom = hasRoom || pending
		if pending == device.Selected {
			continue
		}
		prefix := "+ "
		if !pending {
			prefix = "− "
		}
		changes = append(changes, prefix+tuiText(device.Name))
	}
	hint := "ENTER TO APPLY"
	switch {
	case m.stale:
		hint = "WAIT FOR REFRESH"
	case m.confirmation != nil:
		hint = "CONFIRMING"
	case m.busy || m.refreshing:
		hint = "WAIT FOR MUSIC"
	case !hasRoom:
		hint = "ADD A ROOM"
	}
	label := "◆ PENDING ROUTE"
	if width < 60 {
		label = "◆ PENDING"
	}
	left := fmt.Sprintf("%s (%d)  %s", label, len(changes), strings.Join(changes, ", "))
	line := joinTUISides(m.paint(tuiColorYellow, clipRunes(left, width-lipgloss.Width(hint)-1)), m.paint(tuiColorYellow, hint), width)
	return m.renderSurface(line, width, tuiColorPending)
}

func (m tuiModel) renderNotice(width int) string {
	if strings.TrimSpace(m.notice) == "" {
		return ""
	}
	color := tuiColorMuted
	symbol := "·"
	switch m.noticeKind {
	case tuiNoticeWarning, tuiNoticeBlocked:
		color, symbol = tuiColorYellow, "!"
	case tuiNoticeError:
		color, symbol = tuiColorOrange, "!"
	}
	return m.paint(color, clipRunes(symbol+" "+tuiText(m.notice), width))
}

func (m tuiModel) renderStatus(width int) string {
	left, compact := "● Music connected", "● connected"
	color := tuiColorGreen
	switch {
	case m.connecting():
		left, compact, color = "Connecting to Music…", "Connecting", tuiColorBlue
	case m.snapshot == nil:
		left, compact, color = "! Music disconnected · retrying", "! disconnected", tuiColorOrange
		if width < 52 {
			left = "! Disconnected · retrying"
		}
	case m.stale:
		left, compact, color = "! Snapshot stale · retrying", "! stale", tuiColorOrange
	case !m.lastUpdated.IsZero():
		age := relativeRefreshAge(m.lastUpdated)
		left = "● Music connected · refreshed " + age
		if width < 64 {
			left = "● Music connected · " + age
		}
	}
	const essentials = "? help  q quit"
	if m.opts.verbose && m.lastAction != "" {
		action := tuiText(m.lastAction)
		timing := " " + m.lastTiming.Round(time.Millisecond).String()
		budget := width - lipgloss.Width(essentials) - 5
		if lipgloss.Width(left+" · "+action+timing) > budget {
			left = compact
			action = clipRunes(action, budget-lipgloss.Width(left+" · "+timing))
		}
		left += " · " + action + timing
	}
	right := "space play/pause  x route  ± volume  ? help  q quit"
	if width < 110 {
		right = "space play/pause  ? help  q quit"
	}
	if width < 72 || lipgloss.Width(left)+lipgloss.Width(right)+5 > width {
		right = essentials
	}
	left = clipRunes(left, width-lipgloss.Width(right)-5)
	return joinTUISides("  "+m.paint(color, left), m.paint(tuiColorMuted, right)+"  ", width)
}

func (m tuiModel) renderHelp(width int) []string {
	entries := []string{
		"space  play/pause current Music session",
		"n / b  next / previous track",
		"s      stop playback",
		"↑↓ j/k focus a Room",
		"x      stage focused Room in/out of route",
		"enter  apply pending route",
		"+ / -  adjust focused Room volume by 5",
		"r      refresh now",
		"?      close help",
		"q      quit",
	}
	lines := []string{"", m.paint(tuiColorMuted, "KEYS")}
	for _, entry := range entries {
		lines = append(lines, clipRunes(entry, width))
	}
	lines = append(lines, "", m.paint(tuiColorMuted, "Colors: pink playback · blue focus/route · yellow pending · orange errors · green live"))
	return lines
}

func (m tuiModel) renderCanvas(lines []string, width, height int) string {
	if height <= 0 || width <= 0 {
		return ""
	}
	rows := make([]string, height)
	if len(lines) > 0 {
		// Reserve the footer even when a resize hides part of the body.
		copy(rows[:height-1], lines[:len(lines)-1])
		rows[height-1] = lines[len(lines)-1]
	}
	for index, line := range rows {
		line = clipStyledLine(line, width)
		line = padTUILine(line, width)
		if m.opts.noColor {
			rows[index] = line
			continue
		}
		background := tuiColorMidnight
		if index == 0 || index == len(rows)-1 {
			background = tuiColorMidnightDeep
		}
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(tuiColorText)).Background(lipgloss.Color(background))
		rows[index] = renderANSIStyle(style, line)
	}
	return strings.Join(rows, "\n")
}

func (m tuiModel) paint(color, value string) string {
	if m.opts.noColor {
		return value
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(value)
}

func (m tuiModel) strong(value string) string {
	if m.opts.noColor {
		return value
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(tuiColorText)).Bold(true).Render(value)
}

func (m tuiModel) focus(value string) string {
	if m.opts.noColor {
		return value
	}
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(tuiColorText)).Background(lipgloss.Color(tuiColorFocus))
	return renderANSIStyle(style, value)
}

func (m tuiModel) renderSurface(value string, width int, background string) string {
	value = padTUILine(clipStyledLine(value, width), width)
	if m.opts.noColor {
		return value
	}
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(tuiColorText)).Background(lipgloss.Color(background))
	return renderANSIStyle(style, value)
}

func renderANSIStyle(style lipgloss.Style, value string) string {
	// Lip Gloss resets nested spans with SGR 0. Reapply the containing style
	// after each reset so foreground-only labels cannot punch holes through a
	// panel or focused-row background.
	const marker = "x"
	template := style.Render(marker)
	markerIndex := strings.Index(template, marker)
	if markerIndex < 0 {
		return style.Render(value)
	}
	prefix := template[:markerIndex]
	suffix := template[markerIndex+len(marker):]
	value = strings.ReplaceAll(value, "\x1b[0m", "\x1b[0m"+prefix)
	return prefix + value + suffix
}

func joinTUISides(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return clipStyledLine(left, width)
	}
	return left + strings.Repeat(" ", gap) + right
}

func clipStyledLine(value string, width int) string {
	if width <= 0 || lipgloss.Width(value) <= width {
		return value
	}
	return lipgloss.NewStyle().MaxWidth(width).Render(value)
}

func padTUILine(value string, width int) string {
	gap := width - lipgloss.Width(value)
	if gap <= 0 {
		return value
	}
	return value + strings.Repeat(" ", gap)
}

func insetTUILine(value string, inset int) string {
	return strings.Repeat(" ", max(inset, 0)) + value
}

func insetTUILines(lines []string, inset int) []string {
	insetLines := make([]string, len(lines))
	for index, line := range lines {
		insetLines[index] = insetTUILine(line, inset)
	}
	return insetLines
}

// Normalize only at the display boundary. Room identity and playback
// requests must use the exact names returned by Music.
func tuiText(value string) string {
	if strings.ContainsRune(value, '\x1b') {
		value = ansi.Strip(value)
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, value)
}

func clipRunes(value string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(value, width, "…")
}

func fitTUIColumn(value string, width int) string {
	return padTUILine(clipStyledLine(value, width), width)
}

func rightTUIColumn(value string, width int) string {
	value = clipStyledLine(value, width)
	return strings.Repeat(" ", max(width-lipgloss.Width(value), 0)) + value
}

func compactJoin(separator string, values ...string) string {
	var nonEmpty []string
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			nonEmpty = append(nonEmpty, value)
		}
	}
	return strings.Join(nonEmpty, separator)
}

func relativeRefreshAge(at time.Time) string {
	age := time.Since(at)
	if age < time.Second {
		return "just now"
	}
	return age.Round(time.Second).String() + " ago"
}
