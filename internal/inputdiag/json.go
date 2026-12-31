// Package inputdiag adds source positions to text and JSON decoding errors.
package inputdiag

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

// JSON reports the last byte read by encoding/json. skipped is the number
// of leading bytes removed from the original source before decoding.
func JSON(source []byte, skipped int, err error) error {
	var offset int64
	var syntax *json.SyntaxError
	var mismatch *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		offset = syntax.Offset
	case errors.As(err, &mismatch):
		offset = mismatch.Offset
	default:
		return err
	}
	if skipped < 0 || skipped > len(source) || offset <= 0 || offset > int64(len(source)-skipped) {
		return err
	}
	return located(source[:skipped+int(offset)-1], err)
}

// UTF8 reports the first malformed byte before a decoder can silently
// substitute U+FFFD. A literal U+FFFD occupies three bytes and is valid.
func UTF8(source []byte) error {
	if utf8.Valid(source) {
		return nil
	}
	for i := 0; i < len(source); {
		r, n := utf8.DecodeRune(source[i:])
		if r == utf8.RuneError && n == 1 {
			return located(source[:i], errors.New("invalid UTF-8"))
		}
		i += n
	}
	return nil
}

func located(before []byte, err error) error {
	line := 1 + bytes.Count(before, []byte{'\n'})
	column := len(before) - bytes.LastIndexByte(before, '\n')
	return fmt.Errorf("%w (line %d, byte column %d)", err, line, column)
}
