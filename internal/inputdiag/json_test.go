package inputdiag

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestJSONPositions(t *testing.T) {
	for _, tc := range []struct{ source, location string }{
		{"{\r\n  !}", "line 2, byte column 3"},
		{"{\"π\": !}", "line 1, byte column 8"},
		{"{", "line 1, byte column 1"},
	} {
		var v any
		source := []byte(tc.source)
		err := json.Unmarshal(source, &v)
		got := JSON(source, 0, err)
		if got == nil || !errors.Is(got, err) || !strings.Contains(got.Error(), tc.location) {
			t.Errorf("%q: got %v, want %s", source, got, tc.location)
		}
	}
}
func TestJSONWithoutPosition(t *testing.T) {
	for _, err := range []error{nil, errors.New("other"), &json.SyntaxError{}, &json.UnmarshalTypeError{Offset: 2}} {
		if got := JSON([]byte(" x"), 1, err); got != err {
			t.Errorf("%v changed to %v", err, got)
		}
	}
}
