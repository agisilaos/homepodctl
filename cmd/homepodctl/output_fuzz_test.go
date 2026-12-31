package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/agisilaos/homepodctl/internal/music"
)

func FuzzPlaylistOutput(f *testing.F) {
	f.Add("A\t1", "夜\nJazz\r")
	f.Add("", "\"\\")
	f.Fuzz(func(t *testing.T, id, name string) {
		rows := []music.UserPlaylist{{PersistentID: id, Name: name, Smart: true}}
		var buf bytes.Buffer
		if err := printPlaylistRows(&buf, rows, true); err != nil {
			t.Fatal(err)
		}
		fields := textRows(t, buf.String(), 2)[0]
		for i, raw := range []string{id, name} {
			got := fields[i]
			if strings.ContainsAny(raw, "\n\r\t") {
				var err error
				got, err = strconv.Unquote(got)
				if err != nil {
					t.Fatal(err)
				}
			}
			if got != raw {
				t.Fatalf("lost column %d: %q != %q", i, got, raw)
			}
		}
		if !utf8.ValidString(id) || !utf8.ValidString(name) {
			return
		}
		buf.Reset()
		if err := json.NewEncoder(&buf).Encode(rows); err != nil {
			t.Fatal(err)
		}
		var decoded []music.UserPlaylist
		if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil || len(decoded) != 1 || decoded[0].PersistentID != id || decoded[0].Name != name || !decoded[0].Smart {
			t.Fatalf("invalid playlist JSON %q: %v", buf.String(), err)
		}
	})
}

func FuzzAliasTable(f *testing.F) {
	f.Add("Chill\v\f\xff")
	f.Add("月\r\n\t日")
	f.Add("no delimiters")
	f.Fuzz(func(t *testing.T, raw string) {
		var buf bytes.Buffer
		row := aliasRow{Name: raw, Backend: "native", Rooms: []string{raw, "Study"}, Target: raw}
		if err := printAliasesTable(&buf, []aliasRow{row}, true); err != nil {
			t.Fatal(err)
		}
		textRows(t, buf.String(), 1)
		cell := raw
		if strings.ContainsAny(raw, "\v\f\r\n\t") || strings.IndexByte(raw, 0xff) >= 0 {
			cell = strconv.Quote(raw)
		}
		if want := cell + "  native  " + cell + ",Study  " + cell + "\n"; buf.String() != want {
			t.Fatalf("got %q, want %q", buf.String(), want)
		}
	})
}

func TestDeviceTableShortWrites(t *testing.T) {
	for _, plain := range []bool{false, true} {
		sink := &shortOutput{}
		err := printDevicesTable(sink, []music.AirPlayDevice{{Name: "Kitchen"}}, plain)
		if !errors.Is(err, io.ErrShortWrite) || sink.calls != 1 {
			t.Fatalf("plain=%t err=%v calls=%d", plain, err, sink.calls)
		}
	}
}

type interruptedRows struct {
	data              bytes.Buffer
	remaining, failed int
}

func (w *interruptedRows) Write(p []byte) (int, error) {
	n := min(len(p), w.remaining)
	w.data.Write(p[:n])
	w.remaining -= n
	if n < len(p) {
		w.failed++
		return n, io.ErrClosedPipe
	}
	return n, nil
}

func TestPlaylistRowInterruption(t *testing.T) {
	const prefix = "1\tFirst\n2\tSe"
	w := &interruptedRows{remaining: len(prefix)}
	err := printPlaylistRows(w, []music.UserPlaylist{{PersistentID: "1", Name: "First"}, {PersistentID: "2", Name: "Second"}, {PersistentID: "3", Name: "Last"}}, true)
	if !errors.Is(err, io.ErrClosedPipe) || w.data.String() != prefix || w.failed != 1 {
		t.Fatalf("error=%v delivered=%q failures=%d", err, w.data.String(), w.failed)
	}
}
