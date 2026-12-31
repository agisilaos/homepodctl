package playlisthelper

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"
	"testing/iotest"
)

func FuzzRequestFrame(f *testing.F) {
	const maxSequence = "18446744073709551615"
	for _, prefix := range []string{"", "D", "N", "Q000000000000aBcD:"} {
		for _, number := range []string{"", "0", "00" + maxSequence, maxSequence, "18446744073709551616"} {
			f.Add(prefix + number)
		}
	}
	for _, id := range []string{"Q+123456789abcdef:1", "Q0x123456789abcde:0", "Q0000000000000000:01", "D01\n", "N١"} {
		f.Add(id)
	}
	grammar := regexp.MustCompile(`^([DN]|Q([0-9a-fA-F]{16}):)?([0-9]+)$`)
	f.Fuzz(func(t *testing.T, id string) {
		got, ok := parseRequest(id)
		parts := grammar.FindStringSubmatch(id)
		if parts == nil {
			if ok {
				t.Errorf("accepted %q", id)
			}
			return
		}
		digits := strings.TrimLeft(parts[3], "0")
		fits := len(digits) < len(maxSequence) || len(digits) == len(maxSequence) && digits <= maxSequence
		if ok != fits {
			t.Fatalf("sequence %q accepted=%t", digits, ok)
		}
		if !ok {
			return
		}
		want := listPlaylists
		if parts[1] != "" {
			want = helperOperation(parts[1][0])
		}
		if got.operation != want || got.playlistID != parts[2] {
			t.Errorf("%q decoded as %+v", id, got)
		}
	})
}

func TestHelperFrameFailureAfterSuccess(t *testing.T) {
	for label, reader := range map[string]io.Reader{
		"malformed middle": strings.NewReader("1\nN!\nD3\n"),
		"oversized":        strings.NewReader("1\n" + strings.Repeat("0", bufio.MaxScanTokenSize+1) + "\nD3\n"),
		"read failure":     io.MultiReader(strings.NewReader("1\n"), iotest.ErrReader(errors.New("read error"))),
	} {
		t.Run(label, func(t *testing.T) {
			var out bytes.Buffer
			calls := 0
			status := serveRequests(reader, &out, func(helperRequest) (any, int32) { calls++; return []string{"done"}, 0 })
			if status != 1 || calls != 1 || out.String() != "1 [\"done\"]\n" {
				t.Fatalf("status=%d calls=%d output=%q", status, calls, out.String())
			}
		})
	}
}

type interruptedBody struct {
	bytes.Buffer
	remaining int
}

func (w *interruptedBody) Write(p []byte) (int, error) {
	n := min(len(p), w.remaining)
	w.Buffer.Write(p[:n])
	w.remaining -= n
	if n != len(p) {
		return n, io.ErrClosedPipe
	}
	return n, nil
}

func TestHelperLargeFrameBoundaries(t *testing.T) {
	title := strings.Repeat("夜\r\nMix\t 🎵", 4000)
	read := func(req helperRequest) (any, int32) {
		if req.operation == listDevices {
			return nil, -1712
		}
		return []string{title}, 0
	}
	const input = "D1\nQ0123456789ABCDEF:2\nD3\n"
	var output bytes.Buffer
	if serveRequests(strings.NewReader(input), &output, read) != 0 {
		t.Fatal("failed to deliver large frame")
	}
	lines := strings.Split(output.String(), "\n")
	if len(lines) != 4 || lines[0] != "D1 !-1712" || lines[2] != "D3 !-1712" || lines[3] != "" {
		t.Fatal("reply framing changed")
	}
	payload, ok := strings.CutPrefix(lines[1], "Q0123456789ABCDEF:2 ")
	var decoded []string
	if !ok || json.Unmarshal([]byte(payload), &decoded) != nil || len(decoded) != 1 || decoded[0] != title {
		t.Fatal("large title failed to round trip")
	}
	const limit = 5000
	sink := &interruptedBody{remaining: limit}
	calls := 0
	status := serveRequests(strings.NewReader(input), sink, func(req helperRequest) (any, int32) { calls++; return read(req) })
	if status != 1 || calls != 2 || !bytes.Equal(sink.Bytes(), output.Bytes()[:limit]) {
		t.Fatalf("interrupted status=%d calls=%d bytes=%d", status, calls, sink.Len())
	}
}

func TestUnsupportedLibraryFrames(t *testing.T) {
	var out bytes.Buffer
	if serveRequests(strings.NewReader("0001\nQ00000000000000aB:02\n"), &out, nil) != 0 || out.String() != "0001 !unsupported\nQ00000000000000aB:02 !unsupported\n" {
		t.Fatal(out.String())
	}
}
