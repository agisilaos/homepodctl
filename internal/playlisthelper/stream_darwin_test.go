package playlisthelper

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestHelperProcessIdentity(t *testing.T) {
	original, wasEnabled := os.Args, enabled
	t.Cleanup(func() { os.Args, enabled = original, wasEnabled })
	Enable()
	if !Enabled() {
		t.Fatal("host opt-in did not enable the Darwin helper")
	}
	child, err := Command()
	if err != nil {
		t.Fatal(err)
	}
	os.Args = child.Args
	if !IsChild() {
		t.Fatal("helper failed to recognize its own command")
	}
	for _, args := range [][]string{nil, {name}, {"homepodctl", protocol}, {name, "--other"}, {name, protocol, "play"}} {
		os.Args = args
		if IsChild() {
			t.Errorf("treated %q as a helper", args)
		}
	}
}

func TestHelperStream(t *testing.T) {
	const id = "a123456789ABCDEF"
	const input = "0007\nD0008\nN9\nQ" + id + ":10\n"
	var output bytes.Buffer
	var calls []helperOperation
	read := func(req helperRequest) (any, int32) {
		if bytes.Count(output.Bytes(), []byte("\n")) != len(calls) {
			t.Fatal("previous reply was not flushed before dispatch")
		}
		calls = append(calls, req.operation)
		switch req.operation {
		case listPlaylists:
			return []string{"Νύχτα\nMix\t1"}, 0
		case listDevices:
			return nil, -1743
		case nowPlaying:
			return nil, playerChanged
		case lookupName:
			if req.playlistID != id {
				t.Fatal(req)
			}
			return []string{"Found"}, 0
		}
		t.Fatal(req)
		return nil, 0
	}
	got := serveRequests(strings.NewReader(input), &output, read)
	want := "0007 [\"Νύχτα\\nMix\\t1\"]\nD0008 !-1743\nN9 !changed\nQ" + id + ":10 [\"Found\"]\n"
	if got != 0 || output.String() != want || !slices.Equal(calls, []helperOperation{listPlaylists, listDevices, nowPlaying, lookupName}) {
		t.Fatalf("status=%d output=%q calls=%v", got, output.String(), calls)
	}
	output.Reset()
	if serveRequests(strings.NewReader("N1\nD2\n"), &output, nil) != 0 || output.String() != "N1 !unsupported\nD2 !unsupported\n" {
		t.Fatal(output.String())
	}
	output.Reset()
	if serveRequests(strings.NewReader("D1\n"), &output, func(helperRequest) (any, int32) { return nil, playerChanged }) != 0 || output.String() != "D1 !1\n" {
		t.Fatal(output.String())
	}
}

func TestHelperStreamInputErrors(t *testing.T) {
	for label, reader := range map[string]io.Reader{
		"malformed":     strings.NewReader("wrong\nD2\n"),
		"oversized":     strings.NewReader(strings.Repeat("0", bufio.MaxScanTokenSize+1) + "\n"),
		"input failure": iotest.ErrReader(errors.New("read error")),
	} {
		t.Run(label, func(t *testing.T) {
			var output bytes.Buffer
			read := func(helperRequest) (any, int32) { t.Fatal("unexpected read"); return nil, 0 }
			if serveRequests(reader, &output, read) != 1 || output.Len() != 0 {
				t.Fatal(output.String())
			}
		})
	}
	if serveRequests(strings.NewReader(""), io.Discard, nil) != 0 {
		t.Error("EOF should be clean")
	}
}

type partialReply struct{ limit int }

func (w partialReply) Write(p []byte) (int, error) { return min(w.limit, len(p)), nil }

func TestHelperStreamDelivery(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
		rows  any
		code  int32
	}{
		{"prefix", 1, []string{"list"}, 0},
		{"status", 4, nil, -1712},
		{"json", 5, []string{"list"}, 0},
		{"encoding", 4096, make(chan int), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			read := func(helperRequest) (any, int32) { calls++; return tc.rows, tc.code }
			got := serveRequests(strings.NewReader("1\n2\n"), partialReply{tc.limit}, read)
			if got != 1 || calls != 1 {
				t.Fatalf("result=%d calls=%d", got, calls)
			}
		})
	}
}

func TestHelperReadDispatch(t *testing.T) {
	for _, tc := range []struct {
		op    helperOperation
		query string
	}{
		{listPlaylists, playlistProperties}, {listDevices, deviceProperties}, {lookupName, "pPIS"}, {nowPlaying, "pTrk"},
	} {
		a := fixtureEvents(0)
		var called bool
		a.build = func(_, _, _ uint32, _ string, _ int, _ int16, _ int32, _ *aeDesc, _ uintptr, query string) int32 {
			called = true
			if !strings.Contains(query, tc.query) {
				t.Errorf("operation %q: %s", tc.op, query)
			}
			return -1743
		}
		if _, status := a.read(helperRequest{operation: tc.op, playlistID: "0123456789ABCDEF"}); status != -1743 || !called {
			t.Fatal(tc.op, status)
		}
	}
}
