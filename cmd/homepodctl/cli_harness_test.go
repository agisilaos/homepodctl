package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type cliResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

type cliHarness struct {
	bin  string
	home string
	env  []string
}

func newCLIHarness(t *testing.T) *cliHarness {
	t.Helper()
	cli := &cliHarness{bin: buildCLIBinary(t), home: t.TempDir()}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "HOME", "XDG_CONFIG_HOME", "HOMEPODCTL_VERBOSE", "PATH":
			continue
		}
		cli.env = append(cli.env, entry)
	}
	// Tests that exercise backends supply their own directory of fixtures.
	cli.env = append(cli.env, "HOME="+cli.home, "XDG_CONFIG_HOME="+filepath.Join(cli.home, "config"), "PATH="+t.TempDir())
	return cli
}

func TestHarnessEnvironment(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cli := newCLIHarness(t)
	cli.bin = "/bin/sh"
	result := cli.run(t, "-c", `printf '%s\n%s' "$XDG_CONFIG_HOME" "$PATH"`)
	if result.ExitCode != 0 {
		t.Fatal(result.ExitCode)
	}
	config, path, _ := strings.Cut(result.Stdout, "\n")
	entries, err := os.ReadDir(path)
	if config != filepath.Join(cli.home, "config") || err != nil || len(entries) != 0 {
		t.Fatalf("config=%q PATH=%q err=%v", config, path, err)
	}
}

func (cli *cliHarness) command(t *testing.T, args ...string) (*exec.Cmd, context.Context, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	cmd := exec.CommandContext(ctx, cli.bin, args...)
	cmd.Env = cli.env
	cmd.WaitDelay = 2 * time.Second
	return cmd, ctx, cancel
}

func (cli *cliHarness) run(t *testing.T, args ...string) cliResult {
	t.Helper()
	return cli.runInput(t, "", args...)
}

func (cli *cliHarness) runInput(t *testing.T, input string, args ...string) cliResult {
	t.Helper()
	cmd, ctx, cancel := cli.command(t, args...)
	defer cancel()
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result := cliResult{Stdout: stdout.String(), Stderr: stderr.String()}
	if err != nil {
		if ctx.Err() != nil {
			t.Fatalf("run %q: %v\nstdout:\n%s\nstderr:\n%s", cmd.Args, ctx.Err(), result.Stdout, result.Stderr)
		}
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run %q: %v\nstdout:\n%s\nstderr:\n%s", cmd.Args, err, result.Stdout, result.Stderr)
		}
		result.ExitCode = exitErr.ExitCode()
	}
	t.Logf("run %q exit=%d\nstdout:\n%s\nstderr:\n%s", cmd.Args, result.ExitCode, result.Stdout, result.Stderr)
	return result
}
