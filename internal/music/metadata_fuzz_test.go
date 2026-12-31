package music

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func FuzzPlayerMetadata(f *testing.F) {
	for _, raw := range []string{songReply, stoppedReply, "playing\tNaN", "paused\t-Inf", "3,2e5", "+Inf", "NaN", "1e999"} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if _, err := json.Marshal(parseFloatLoose(raw)); err != nil {
			t.Fatal(err)
		}
		if details, err := decodePlayerScript([]byte(raw)); err == nil {
			if !utf8.ValidString(raw) {
				t.Fatal("accepted corrupt player text")
			}
			if _, err := json.Marshal(details); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func FuzzDeviceMetadata(f *testing.F) {
	for _, s := range []string{deviceReply, "null", "[]", "[{}]", strings.Replace(deviceReply, "Desk", "\xff", 1)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		devices, err := decodeDevices([]byte(raw))
		if err != nil {
			if devices != nil {
				t.Fatal("partial result on error")
			}
			return
		}
		if !utf8.ValidString(raw) || !json.Valid([]byte(raw)) {
			t.Fatal("invalid device JSON accepted")
		}
		if len(devices) > 0 {
			broken := strings.TrimSuffix(strings.TrimSpace(raw), "]") + ",null]"
			if partial, err := decodeDevices([]byte(broken)); err == nil || partial != nil {
				t.Fatal("accepted invalid final row")
			}
		}
	})
}

func FuzzPlaylistRecord(f *testing.F) {
	f.Add(" \t月 🎵\n", " id ", true, false)
	f.Add("", "0", false, true)
	f.Fuzz(func(t *testing.T, name, id string, smart, genius bool) {
		if !utf8.ValidString(name) || !utf8.ValidString(id) {
			return
		}
		row := UserPlaylist{Name: name, PersistentID: id, Smart: smart, Genius: genius}
		b, err := json.Marshal([]UserPlaylist{row})
		if err != nil {
			t.Fatal(err)
		}
		records, err := decodePlaylistRecords(b)
		if strings.TrimSpace(id) == "" {
			if err == nil || records != nil {
				t.Fatal("accepted blank ID")
			}
			return
		}
		if err != nil || len(records) != 1 || playlistFromRecord(records[0]) != row {
			t.Fatalf("lost playlist %q: %v", b, err)
		}
	})
}

func FuzzPlaylistRanking(f *testing.F) {
	f.Add("A\tπ|a π|🎵 Aπ|A\u2060 π|aπ", "a π")
	f.Add("月|月と月|月月|月月月|月と月と月", "月月月")
	f.Add("aa|\u200d| \u00a0 a ", "\u200d")
	prefix := strings.Repeat("月", 16)
	f.Add(prefix+"aaaX|"+prefix+"aaXa|"+prefix+"aXaa", "x")
	f.Fuzz(func(t *testing.T, names, q string) {
		if len(names)+len(q) > 4096 || !utf8.ValidString(names) || !utf8.ValidString(q) {
			return
		}
		var rows []UserPlaylist
		var records []playlistRecord
		for i, name := range strings.SplitN(names, "|", 32) {
			canonical := canonicalizeName(name)
			if canonicalizeName(canonical) != canonical || strings.ToLower(canonical) != referenceName(name) {
				t.Fatalf("bad normalization %q -> %q", name, canonical)
			}
			p := UserPlaylist{Name: name, PersistentID: strconv.Itoa(i), Smart: i%2 == 0, Genius: i%3 == 0}
			rows = append(rows, p)
			records = append(records, playlistRecord{Name: &p.Name, PersistentID: &p.PersistentID, Smart: &p.Smart, Genius: &p.Genius})
		}
		got := rankPlaylists(records, strings.ToLower(canonicalizeName(q)))
		if want := referenceRanking(rows, q); !slices.Equal(got, want) {
			t.Fatalf("%q: got %v, want %v", q, got, want)
		}
	})
}

func FuzzScriptString(f *testing.F) {
	f.Add("夜\\\"\n\t\r\\")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) {
			return
		}
		// The two literal syntaxes share quote and backslash escaping. Go needs escaped newlines.
		quoted := strings.ReplaceAll(quoteAppleScriptString(s), "\n", "\\n")
		if got, err := strconv.Unquote(quoted); err != nil || got != s {
			t.Fatalf("quoted %q decoded as %q: %v", quoted, got, err)
		}
	})
}
