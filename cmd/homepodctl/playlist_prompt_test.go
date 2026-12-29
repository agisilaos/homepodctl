package main

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
)

func TestCharacterDeviceIsNotATerminal(t *testing.T) {
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	stdin, stdout := os.Stdin, os.Stdout
	defer func() { os.Stdin, os.Stdout = stdin, stdout }()
	os.Stdin, os.Stdout = null, null
	if tuiTerminalAvailable() {
		t.Error("dashboard accepted null device")
	}
	_, err = choosePlaylist([]music.UserPlaylist{{Name: "A"}, {Name: "B"}}, true)
	if err == nil || classifyExitCode(err) != exitUsage || !strings.Contains(err.Error(), "interactive stdin") {
		t.Errorf("chooser accepted null device: %v", err)
	}
}

func TestPlaylistPrompt(t *testing.T) {
	matches := []music.UserPlaylist{{Name: "Focus", PersistentID: "A"}, {Name: "Focus", PersistentID: "B"}}
	var menu strings.Builder
	got, err := promptPlaylist(matches, strings.NewReader(" 2\n"), &menu)
	if err != nil || got.PersistentID != "B" || !strings.Contains(menu.String(), "1) A\tFocus\n  2) B\tFocus\nEnter number: ") {
		t.Fatalf("got %+v, %v, output %q", got, err, menu.String())
	}

	matches[0] = music.UserPlaylist{Name: "Jazz\n\x1b[31mMix\x1b[0m", PersistentID: "A\t1"}
	menu.Reset()
	got, err = promptPlaylist(matches, strings.NewReader("1"), &menu)
	if err != nil || got.Name != matches[0].Name || got.PersistentID != matches[0].PersistentID || !strings.Contains(menu.String(), "1) A 1\tJazz Mix\n") {
		t.Errorf("got %+v, %v, output %q", got, err, menu.String())
	}
}

func TestPlaylistPromptRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{"", "no", "0", "3"} {
		got, err := promptPlaylist([]music.UserPlaylist{{PersistentID: "A"}, {PersistentID: "B"}}, strings.NewReader(input), io.Discard)
		if err == nil || got.PersistentID != "" || (input == "" && !errors.Is(err, io.EOF)) {
			t.Errorf("input %q: got %+v, %v", input, got, err)
		}
	}
}

func TestPlaylistPromptRequiresDelivery(t *testing.T) {
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	for _, tc := range []struct {
		out  io.Writer
		want error
	}{{writer, io.ErrClosedPipe}, {&shortOutput{}, io.ErrShortWrite}} {
		in := strings.NewReader("1")
		got, err := promptPlaylist([]music.UserPlaylist{{PersistentID: "A"}, {PersistentID: "B"}}, in, tc.out)
		if !errors.Is(err, tc.want) || in.Len() != 1 || got.PersistentID != "" {
			t.Errorf("expected %v before selection, got %+v, %v, unread bytes %d", tc.want, got, err, in.Len())
		}
	}
}
