package native

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestShortcutErrorDetails(t *testing.T) {
	old := runShortcutExec
	t.Cleanup(func() { runShortcutExec = old })
	lookup := &exec.Error{Name: "shortcuts", Err: exec.ErrNotFound}
	launch := &os.PathError{Op: "fork/exec", Path: "shortcuts", Err: os.ErrPermission}
	afterStart := errors.New("exit status 1")
	for _, tc := range []struct {
		name               string
		cause, errorTarget error
		uncertain          bool
	}{
		{"missing command", lookup, exec.ErrNotFound, false},
		{"wrapped launch failure", fmt.Errorf("start: %w", launch), launch, false},
		{"after launch", afterStart, afterStart, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runShortcutExec = func(context.Context, string) ([]byte, error) { return []byte("  details\r\n"), tc.cause }
			err := RunShortcut(t.Context(), "Office")
			var failure *ShortcutError
			if !errors.As(err, &failure) || !errors.Is(err, tc.errorTarget) || failure.OutcomeUncertain() != tc.uncertain || failure.Output != "details" || failure.Name != "Office" {
				t.Fatalf("failure: %+v", err)
			}
			if strings.Contains(err.Error(), "uncertain") != tc.uncertain || !strings.Contains(err.Error(), `"Office"`) {
				t.Errorf("diagnostic: %s", err)
			}
		})
	}
}
