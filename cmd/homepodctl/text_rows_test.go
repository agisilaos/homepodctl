package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
)

func textRows(t *testing.T, data string, counts ...int) [][]string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	if len(lines) != len(counts) || strings.Contains(data, "\r") {
		t.Fatalf("expected %d rows, got %q", len(counts), data)
	}
	rows := make([][]string, len(lines))
	for i, line := range lines {
		rows[i] = strings.Split(line, "\t")
		if len(rows[i]) != counts[i] {
			t.Fatalf("row %d: want %d columns in %q", i, counts[i], data)
		}
	}
	return rows
}

func TestPlaylistRowBoundaries(t *testing.T) {
	old := listUserPlaylists
	t.Cleanup(func() { listUserPlaylists = old })
	want := []music.UserPlaylist{{PersistentID: "A\t1", Name: "Line 1\nLine 2\r<song>&"}, {PersistentID: "B", Name: `Τζαζ "🌙" C:\Mix`}}
	listUserPlaylists = func(context.Context, string, int) ([]music.UserPlaylist, error) { return want, nil }
	run := func(flag string) string {
		return captureStdout(t, func() { cmdPlaylists(t.Context(), []string{flag}) })
	}
	rows := textRows(t, run("--plain"), 2, 2)
	if rows[0][0] != `"A\t1"` || rows[0][1] != `"Line 1\nLine 2\r<song>&"` || rows[1][1] != want[1].Name {
		t.Errorf("playlist text: %q", rows)
	}
	var got []music.UserPlaylist
	if err := json.Unmarshal([]byte(run("--json")), &got); err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("playlist JSON: %+v %v", got, err)
	}
}

func TestDeviceRowBoundaries(t *testing.T) {
	var buf bytes.Buffer
	devices := []music.AirPlayDevice{{Name: "A\tB\nC", Kind: "K\vD\fX\xff", NetworkAddress: "private", Volume: 21}, {Name: "Next", Volume: 42}}
	if err := printDevicesTable(&buf, devices, true); err != nil {
		t.Fatal(err)
	}
	rows := textRows(t, buf.String(), 1, 1)
	if strings.Contains(buf.String(), "private") || !strings.Contains(rows[0][0], `"A\tB\nC"`) || !strings.Contains(rows[0][0], `"K\vD\fX\xff"`) || !strings.HasSuffix(rows[0][0], "21") || !strings.Contains(rows[1][0], "Next") {
		t.Errorf("devices: %q", rows)
	}
}

func TestAliasRowBoundaries(t *testing.T) {
	row := aliasRow{Name: "x\ny", Backend: "air\tplay", Rooms: []string{"A\vB", "C"}, Target: "old\rname", PlaylistID: "A\n1"}
	for _, plain := range []bool{false, true} {
		var buf bytes.Buffer
		if err := printAliasesTable(&buf, []aliasRow{row}, plain); err != nil {
			t.Fatal(err)
		}
		want := `"A\n1"`
		if plain {
			want = `"old\rname"`
		} else if !strings.HasPrefix(buf.String(), "NAME") {
			t.Error("missing header")
		}
		data := buf.String()
		if strings.Count(data, "\n") != map[bool]int{true: 1, false: 2}[plain] || !strings.Contains(data, `"x\ny"`) || !strings.Contains(data, `"air\tplay"`) || !strings.Contains(data, `"A\vB",C`) || !strings.Contains(data, want) {
			t.Errorf("plain=%v: %q", plain, data)
		}
	}
}

func TestStatusRowBoundaries(t *testing.T) {
	const room = "Side\nRoom"
	res := statusResult{OK: true, Player: "playing", Route: []string{room, "B"}, Outputs: []statusOutput{{DeviceName: room, Volume: 5}}, Track: &statusTrack{Name: "A\tB", Album: "Album\r2"}}
	plain := captureStdout(t, func() { printStatusPlain(res) })
	rows := textRows(t, plain, 9, 2)
	if rows[0][2] != `"A\tB"` || rows[0][3] != "" || rows[0][4] != `"Album\r2"` || rows[0][6] != `"Side\nRoom",B` || rows[1][1] != `"Side\nRoom"=5` {
		t.Errorf("status: %q", rows)
	}
	human := captureStdout(t, func() { printStatus(res) })
	if !strings.Contains(human, "outputs=\"Side\\nRoom\"(vol=5)\nroute=\"Side\\nRoom\", B\n") || res.Route[0] != room || res.Outputs[0].DeviceName != room {
		t.Errorf("status: %q, %+v", human, res)
	}
}

func TestNowPlayingRowBoundaries(t *testing.T) {
	np := music.NowPlaying{PlayerState: "play\ning", SongRepeat: "a\tb", PlaylistName: "Mix\nA", Track: music.NowPlayingTrack{Name: "A\tB", Artist: "Artist\rC"}, Outputs: []music.AirPlayDevice{{Name: "Room\nA", Volume: 7}}}
	rows := textRows(t, captureStdout(t, func() { printNowPlayingPlain(np) }), 6)
	if rows[0][4] != `"Mix\nA"` || rows[0][5] != `"Room\nA"` {
		t.Errorf("receipt: %q", rows)
	}
	human := captureStdout(t, func() { printNowPlaying(np) })
	if !strings.Contains(human, `state="play\ning"`) || !strings.Contains(human, `repeat="a\tb"`) || !strings.Contains(human, `outputs="Room\nA"(vol=7)`) {
		t.Errorf("receipt: %q", human)
	}
}

func TestDoctorRowBoundaries(t *testing.T) {
	report := doctorReport{Checks: []doctorCheck{{Name: "music-backend", Status: "warn", Message: "a\tb\nc", Tip: "tip\rnext"}}}
	for _, plain := range []bool{true, false} {
		data := captureStdout(t, func() { printDoctorReport(report, plain) })
		if plain {
			textRows(t, data, 4, 4)
		} else {
			textRows(t, data, 1, 3)
		}
		if !strings.Contains(data, `"a\tb\nc"`) || !strings.Contains(data, `"tip\rnext"`) {
			t.Errorf("doctor: %q", data)
		}
	}
}

func TestConfigRoomsRowBoundaries(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	const name = "Room\tA\nB"
	if res := cli.run(t, "config", "set", "defaults.rooms", name, "Other"); res.ExitCode != 0 {
		t.Fatal(res)
	}
	data := cli.run(t, "config", "get", "defaults.rooms")
	rows := textRows(t, data.Stdout, 2)
	if rows[0][0] != `"Room\tA\nB"` || rows[0][1] != "Other" {
		t.Errorf("get: %q", rows)
	}
	var parsed struct{ Value []string }
	result := cli.run(t, "config", "get", "defaults.rooms", "--json")
	if json.Unmarshal([]byte(result.Stdout), &parsed) != nil || len(parsed.Value) != 2 || parsed.Value[0] != name {
		t.Errorf("get JSON: %+v", result)
	}
}

func TestPlaylistRowShortWrite(t *testing.T) {
	for _, plain := range []bool{false, true} {
		out := &shortOutput{}
		err := printPlaylistRows(out, []music.UserPlaylist{{Name: "A"}, {Name: "B"}}, plain)
		if err != io.ErrShortWrite || out.calls != 1 {
			t.Errorf("plain=%v: got %v after %d writes", plain, err, out.calls)
		}
	}
}
