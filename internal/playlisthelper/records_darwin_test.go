package playlisthelper

import (
	"encoding/binary"
	"math"
	"testing"
)

func wordBytes(word uint32) []byte {
	return binary.NativeEndian.AppendUint32(nil, word)
}

func TestPlaylistRecord(t *testing.T) {
	want := playlist{PersistentID: "0123456789ABCDEF", Name: "  Mix\t音楽\n🎵", Smart: false, Genius: true}
	fields := map[string][]byte{"pPIS": []byte(want.PersistentID), "pnam": []byte(want.Name), "pSmt": {0}, "pGns": {1}}
	read := func(key, kind string) ([]byte, int16) {
		b, ok := fields[key]
		if !ok {
			return nil, -1743
		}
		if len(b) == 1 && kind != "bool" || len(b) > 1 && kind != "utf8" {
			t.Fatalf("unexpected %s type %s", key, kind)
		}
		return b, 0
	}
	if p, code := decodePlaylist(read); p != want || code != 0 {
		t.Fatal(p, code)
	}
	for _, key := range []string{"pPIS", "pnam", "pSmt", "pGns"} {
		orig := fields[key]
		delete(fields, key)
		if p, code := decodePlaylist(read); code != -1743 || p != (playlist{}) {
			t.Fatal(key, p, code)
		}
		if len(orig) == 1 {
			fields[key] = nil
			if _, code := decodePlaylist(read); code != -1700 {
				t.Fatal(key, code)
			}
		}
		fields[key] = orig
	}
}

func TestDeviceRecordFields(t *testing.T) {
	fields := map[string][]byte{
		"pKnd": wordBytes(fourCC("kAPT")), "pnam": []byte("客間 📺"), "pPIS": []byte("D"), "pMAC": []byte("address"),
		"pVol": wordBytes(math.MaxUint32), "pAva": {1}, "selc": {0}, "pAct": {0},
	}
	read := func(key, _ string) ([]byte, int16) { return fields[key], 0 }
	d, code := decodeDevice(read)
	if code != 0 || d.Volume != -1 || d.Name != "客間 📺" || d.Kind != "Apple TV" || d.NetworkAddress != "address" || d.PersistentID != "D" {
		t.Fatal(d, code)
	}
	for _, key := range []string{"pKnd", "pVol", "pAva", "selc", "pAct"} {
		orig := fields[key]
		fields[key] = []byte{1, 2}
		if _, code := decodeDevice(read); code != -1700 {
			t.Error(key, code)
		}
		fields[key] = orig
	}
}

func TestPlayerControlFields(t *testing.T) {
	fields := map[string]uint32{"pPlS": fourCC("kPSp"), "pRpt": fourCC("kRp1"), "pShE": 1, "pPos": math.Float32bits(12.75)}
	kinds := map[string]string{"pPlS": "enum", "pRpt": "enum", "pShE": "bool", "pPos": "sing"}
	read := func(key, kind string) (uint32, int32) {
		if kinds[key] != kind {
			t.Fatalf("unexpected %s type %s", key, kind)
		}
		value, ok := fields[key]
		if !ok {
			return 0, -1712
		}
		return value, 0
	}
	want := playerControls{State: "paused", Repeat: "one", Shuffle: true, Position: 12.75}
	if got, e := decodeControls(read); e != 0 || got != want {
		t.Fatal(got, e)
	}
	for key := range kinds {
		orig := fields[key]
		delete(fields, key)
		if _, e := decodeControls(read); e != -1712 {
			t.Error(key, e)
		}
		fields[key] = orig
	}
	for _, key := range []string{"pRpt", "pPlS", "pPos"} {
		orig := fields[key]
		fields[key] = math.MaxUint32
		if _, e := decodeControls(read); e != -1700 {
			t.Error(key, e)
		}
		fields[key] = orig
	}
}

func TestPlayerScalarWidths(t *testing.T) {
	for _, tc := range []struct {
		kind   string
		data   []byte
		want   uint32
		status int32
	}{
		{"bool", []byte{1}, 1, 0}, {"bool", wordBytes(1), 0, -1700}, {"enum", []byte{1}, 0, -1700}, {"enum", wordBytes(fourCC("kAll")), fourCC("kAll"), 0},
	} {
		a := fixtureEvents(1)
		fixtureBytes(a, tc.data)
		if got, status := a.scalar("pRpt", tc.kind); status != tc.status || got != tc.want {
			t.Fatal(tc.kind, got, status)
		}
	}
}

func TestTrackDurationAndMetadata(t *testing.T) {
	for _, tc := range []struct {
		name     string
		duration []byte
		want     int16
	}{
		{"fraction", wordBytes(math.Float32bits(19.25)), 0}, {"short", []byte{1}, -1700}, {"NaN", wordBytes(math.Float32bits(float32(math.NaN()))), -1700}, {"infinite", wordBytes(math.Float32bits(float32(math.Inf(1)))), -1700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got mediaInfo
			code := decodeTrack(&got, func(key, kind string) ([]byte, int16) {
				if key == "pDur" && kind == "sing" {
					return tc.duration, 0
				}
				if key == "pArt" {
					return []byte("Ελένη\t🎵"), 0
				}
				return nil, -1701
			})
			if code != tc.want || code == 0 && (got.Duration != 19.25 || got.Artist != "Ελένη\t🎵") {
				t.Fatal(got, code)
			}
		})
	}
}

func TestPlayerReadFailureBoundaries(t *testing.T) {
	for _, failAt := range []int{1, 2, 3} {
		calls := 0
		step := func() int32 {
			calls++
			if calls == failAt {
				return -1743
			}
			return 0
		}
		rows, code := readPlayer(func() (mediaInfo, int32) { return mediaInfo{}, step() }, func() (playerControls, int32) { return playerControls{}, step() })
		if calls != failAt || code != -1743 || rows != nil {
			t.Fatalf("failure at %d: calls=%d status=%d rows=%v", failAt, calls, code, rows)
		}
	}
}

func TestTextDescriptorIntegrity(t *testing.T) {
	// Invalid descriptor bytes must not reach the JSON encoder. It replaces
	// them with U+FFFD, which could also occur in a real playlist title.
	for _, key := range []string{"pnam", "pPIS", "pMAC", "pArt", "pAlb"} {
		t.Run(key, func(t *testing.T) {
			read := func(field, kind string) ([]byte, int16) {
				if field == key {
					return []byte("bad\xfftext"), 0
				}
				switch kind {
				case "enum":
					return wordBytes(fourCC("kAPH")), 0
				case "long", "sing":
					return wordBytes(0), 0
				case "bool":
					return []byte{0}, 0
				}
				return []byte("valid"), 0
			}
			if key == "pnam" || key == "pPIS" {
				if got, code := decodePlaylist(read); code != -1700 || got != (playlist{}) {
					t.Errorf("playlist: %+v, %d", got, code)
				}
			}
			if key == "pnam" || key == "pPIS" || key == "pMAC" {
				if got, code := decodeDevice(read); code != -1700 {
					t.Errorf("device: %+v, %d", got, code)
				}
			}
			if key != "pMAC" {
				var track mediaInfo
				if code := decodeTrack(&track, read); code != -1700 {
					t.Errorf("track: %+v, %d", track, code)
				}
			}
		})
	}
	for _, value := range []string{"", "A\x00B", "Mix\ufffd🎵"} {
		got, code := textProperty(func(string, string) ([]byte, int16) { return []byte(value), 0 }, "pnam")
		if code != 0 || got != value {
			t.Errorf("%q became %q (status %d)", value, got, code)
		}
	}
	if _, code := textProperty(func(string, string) ([]byte, int16) { return []byte{0xff}, -1743 }, "pnam"); code != -1743 {
		t.Errorf("lost original failure: %d", code)
	}
}

func TestOptionalTextPresence(t *testing.T) {
	for _, tc := range []struct {
		value            string
		status, wantCode int16
		want             string
	}{
		{"", -1701, 0, "original"}, {"", 0, 0, ""}, {"\xff", 0, -1700, "original"},
	} {
		got := "original"
		code := optionalText(func(string, string) ([]byte, int16) { return []byte(tc.value), tc.status }, "pArt", &got)
		if code != tc.wantCode || got != tc.want {
			t.Errorf("%+v: %q, %d", tc, got, code)
		}
	}
}
