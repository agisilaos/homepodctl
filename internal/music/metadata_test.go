package music

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestCorruptReaderText(t *testing.T) {
	for _, name := range []string{"Kitchen\xff", "Kitchen\ufffd"} {
		corrupt := strings.HasSuffix(name, "\xff")
		devices, err := decodeDevices([]byte(strings.Replace(deviceReply, " Desk ", name, 1)))
		if corrupt {
			if devices != nil || err == nil || !strings.Contains(err.Error(), "UTF-8") {
				t.Errorf("device: %+v, %v", devices, err)
			}
		} else if err != nil || len(devices) != 1 || devices[0].Name != name {
			t.Errorf("device: %+v, %v", devices, err)
		}
		player, err := decodePlayerScript([]byte(strings.Replace(songReply, `"Album":"Album"`, `"Album":"`+name+`"`, 1)))
		if corrupt {
			if err == nil || !strings.Contains(err.Error(), "UTF-8") {
				t.Errorf("player: %+v, %v", player, err)
			}
		} else if err != nil || player.Track.Album != name {
			t.Errorf("player: %+v, %v", player, err)
		}
		raw := "playing\t1\ttrue\toff\tMix\tID\t" + name + "\tArtist\tAlbum\t5\tT"
		player, err = decodePlayerScript([]byte(raw))
		if corrupt {
			want := fmt.Sprintf("invalid UTF-8 in player metadata from osascript (line 1, byte column %d)", strings.IndexByte(raw, 0xff)+1)
			if err == nil || err.Error() != want || player.Track.Name != "" {
				t.Errorf("legacy: %+v, %v", player, err)
			}
		} else if err != nil || player.Track.Name != name {
			t.Errorf("legacy: %+v, %v", player, err)
		}
	}
	oldRead, oldScript := playlistExec, runAppleScriptExec
	t.Cleanup(func() { playlistExec, runAppleScriptExec = oldRead, oldScript })
	playlistExec = func(context.Context) ([]byte, error) {
		return []byte(strings.Replace(focusReply, "Focus", "Foc\xffus", 1)), nil
	}
	if rows, err := ListUserPlaylists(t.Context(), "", 0); rows != nil || err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Errorf("list: %+v, %v", rows, err)
	}
	if rows, err := SearchUserPlaylists(t.Context(), "Foc"); rows != nil || err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Errorf("search: %+v, %v", rows, err)
	}
	runAppleScriptExec = func(context.Context, string) ([]byte, error) { return []byte("Mix\xff"), nil }
	if name, err := FindUserPlaylistNameByPersistentID(t.Context(), "short"); name != "" || err == nil || err.Error() != "invalid UTF-8 in playlist reply (line 1, byte column 4)" {
		t.Errorf("lookup: %q, %v", name, err)
	}
}

func TestLegacyPlayerNumbers(t *testing.T) {
	for _, v := range []struct {
		pos, duration         string
		wantPos, wantDuration float64
	}{
		{"NaN", "1,5", 0, 1.5}, {"-2,5", "Infinity", -2.5, 0}, {"-Inf", "3e2", 0, 300}, {"1e999", "-Infinity", 0, 0},
	} {
		raw := "playing\t" + v.pos + "\ttrue\toff\tMix\tID\tSong\tArtist\tAlbum\t" + v.duration + "\tT"
		got, err := decodePlayerScript([]byte(raw))
		if err != nil || got.PlayerPositionS != v.wantPos || got.Track.DurationS != v.wantDuration || got.Track.Name != "Song" {
			t.Errorf("%+v: %+v, %v", v, got, err)
		}
		if _, err := json.Marshal(got); err != nil {
			t.Errorf("unencodable receipt: %v", err)
		}
	}
}

func TestMetadataPositions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		decode func([]byte) error
	}{
		{"device", func(b []byte) error { _, err := decodeDevices(b); return err }},
		{"player", func(b []byte) error { _, err := decodeNowPlaying(b); return err }},
	} {
		prefix := "[\r\n {\"Name\":\"夜\",\"PersistentID\":"
		column := len(strings.Split(prefix, "\n")[1]) + 1
		var syntax *json.SyntaxError
		if err := tc.decode([]byte(prefix + "!}]")); !errors.As(err, &syntax) || !strings.Contains(err.Error(), fmt.Sprintf("line 2, byte column %d", column)) {
			t.Errorf("%s syntax: %v", tc.name, err)
		}
		var mismatch *json.UnmarshalTypeError
		if err := tc.decode([]byte("[\n{\"Name\":1}]")); !errors.As(err, &mismatch) || !strings.Contains(err.Error(), "line 2, byte column 9") {
			t.Errorf("%s type: %v", tc.name, err)
		}
	}
}

func TestReaderDiagnostics(t *testing.T) {
	assert := func(err error, parts ...string) {
		t.Helper()
		if err == nil || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatalf("missing or unredacted diagnostic: %v", err)
		}
		for _, part := range parts {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("missing %q in %v", part, err)
			}
		}
	}
	late := deviceReply[:len(deviceReply)-1] + `,{"name":"PRIVATE","kind":"HomePod"}]`
	devices, err := decodeDevices([]byte(late))
	if devices != nil {
		t.Fatalf("partial results: %+v", devices)
	}
	assert(err, "record 2", "available")
	for _, field := range []string{"State", "Repeat", "Duration", "Shuffle", "Artist"} {
		var rows []map[string]any
		if err := json.Unmarshal([]byte(songReply), &rows); err != nil {
			t.Fatal(err)
		}
		rows[0]["Name"] = "PRIVATE"
		if field == "State" || field == "Repeat" {
			rows[0][field] = "   "
		} else {
			delete(rows[0], field)
		}
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		_, err = decodeNowPlaying(data)
		assert(err, field)
	}
	_, err = decodeNowPlaying([]byte(`[{"Name":"PRIVATE"},{}]`))
	assert(err, "got 2")
	_, err = decodePlayerScript([]byte("playing\t1\ttrue\toff\tPRIVATE"))
	assert(err, "5 columns")
	_, err = decodePlayerScript([]byte("playing" + strings.Repeat("\tPRIVATE", 1000)))
	assert(err, "more than 11")
	old := playlistExec
	t.Cleanup(func() { playlistExec = old })
	for _, tc := range []struct{ row, want string }{
		{`{"name":"PRIVATE"}`, "missing persistentID"},
		{`{"persistentID":"  ","name":"PRIVATE","smart":true,"genius":false}`, "blank persistentID"},
		{`{"persistentID":"PRIVATE","name":"","smart":false}`, "missing genius"},
	} {
		playlistExec = func(context.Context) ([]byte, error) {
			return []byte(focusReply[:len(focusReply)-1] + "," + tc.row + "]"), nil
		}
		rows, err := ListUserPlaylists(t.Context(), "Focus", 1)
		if rows != nil {
			t.Fatal(rows)
		}
		assert(err, "record 2", tc.want)
	}
}

func TestReaderEmptyArraySemantics(t *testing.T) {
	old := playlistExec
	t.Cleanup(func() { playlistExec = old })
	for _, raw := range []string{"[]", "null"} {
		devices, err := decodeDevices([]byte(raw))
		if devices != nil || (err != nil) != (raw == "null") {
			t.Errorf("devices %s: %+v %v", raw, devices, err)
		}
		playlistExec = func(context.Context) ([]byte, error) { return []byte(raw), nil }
		rows, err := ListUserPlaylists(t.Context(), "", 0)
		if raw == "null" && (err == nil || rows != nil) || raw == "[]" && (err != nil || rows == nil || len(rows) != 0) {
			t.Errorf("playlists %s: %+v %v", raw, rows, err)
		}
	}
}
