package inputdiag

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestEncodingPosition(t *testing.T) {
	for _, tc := range []struct {
		source       string
		line, column int
	}{
		{"\x80", 1, 1}, {"🎵\r\n月\xffPRIVATE", 2, 4}, {"\n\nπ\xc0\xaf", 3, 3}, {"\xed\xa0\x80", 1, 1},
		{"\t�x\xf0\x9f", 1, 6}, {"a\x00b\xff\xff", 1, 4},
	} {
		want := fmt.Sprintf("invalid UTF-8 (line %d, byte column %d)", tc.line, tc.column)
		if err := UTF8([]byte(tc.source)); err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %s", tc.source, err, want)
		}
	}
}

func FuzzEncodingPosition(f *testing.F) {
	f.Add("前\r\nπ�", "suffix")
	f.Add("", "\xff")
	f.Fuzz(func(t *testing.T, prefix, suffix string) {
		if !utf8.ValidString(prefix) {
			return
		}
		if err := UTF8([]byte(prefix)); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(prefix, "\n")
		want := fmt.Sprintf("invalid UTF-8 (line %d, byte column %d)", len(lines), len(lines[len(lines)-1])+1)
		if err := UTF8([]byte(prefix + "\xff" + suffix)); err == nil || err.Error() != want {
			t.Fatalf("%q: got %v, want %s", prefix, err, want)
		}
	})
}
