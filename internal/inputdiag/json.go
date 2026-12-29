// Package inputdiag adds source positions to JSON decoding errors.
package inputdiag

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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
	before := source[:skipped+int(offset)-1]
	line := 1 + bytes.Count(before, []byte{'\n'})
	column := len(before) - bytes.LastIndexByte(before, '\n')
	return fmt.Errorf("%w (line %d, byte column %d)", err, line, column)
}
