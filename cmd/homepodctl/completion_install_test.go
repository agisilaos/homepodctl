package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompletionDestinations(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tc := range []struct{ shell, path, want string }{
		{"zsh", "", ".zsh/completions/_homepodctl"},
		{"fish", "", ".config/fish/completions/homepodctl.fish"},
		{"bash", "~/", "homepodctl"},
		{"zsh", "~/custom.d/", "custom.d/_homepodctl"},
		{"bash", home + "/custom.d/", "custom.d/homepodctl"},
		{"fish", "~/scripts.fish", "scripts.fish"},
		{"zsh", "~/_homepodctl", "_homepodctl"},
		{"zsh", "~/_homepodctl/", "_homepodctl/_homepodctl"},
	} {
		got, err := completionInstallPath(tc.shell, tc.path)
		if err != nil || got != filepath.Join(home, tc.want) {
			t.Errorf("%s %q: got %q, %v, want %s", tc.shell, tc.path, got, err, tc.want)
		}
	}
	t.Setenv("HOME", "")
	if _, err := completionInstallPath("bash", ""); err == nil || !strings.Contains(err.Error(), "home directory") {
		t.Errorf("missing home: %v", err)
	}
}

func TestCompletionInstallMatchesGeneration(t *testing.T) {
	cli := newOfflineRoomCLI(t)
	for _, tc := range []struct{ shell, name string }{{"bash", "homepodctl"}, {"fish", "homepodctl.fish"}, {"zsh", "_homepodctl"}} {
		generated := cli.run(t, "completion", tc.shell)
		if generated.ExitCode != 0 || generated.Stdout == "" {
			t.Fatal(generated.Stderr)
		}
		dir := tc.shell + ".d"
		got := cli.run(t, "-q", "completion", "install", tc.shell, "--path", "~/"+dir+"/")
		if got.ExitCode != 0 || got.Stdout != "" || got.Stderr != "" {
			t.Errorf("%s quiet install: %+v", tc.shell, got)
		}
		file, err := os.ReadFile(filepath.Join(cli.home, dir, tc.name))
		if err != nil || string(file) != generated.Stdout {
			t.Errorf("%s script differs from generated output: %v", tc.shell, err)
		}
	}
}

func TestCompletionInstallExistingFile(t *testing.T) {
	writeCompletionConfig(t, []byte("{}"))
	file := filepath.Join(t.TempDir(), "custom")
	if err := os.WriteFile(file, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if path, err := installCompletion("bash", file); err != nil || path != file {
		t.Fatalf("installed %q: %v", path, err)
	}
	if data, err := os.ReadFile(file); err != nil || !strings.Contains(string(data), "_homepodctl_completion") {
		t.Errorf("missing script: %v", err)
	}
	if _, err := installCompletion("bash", filepath.Join(file, "child.sh")); err == nil || !strings.Contains(err.Error(), "create completion directory") || !errors.As(err, new(*os.PathError)) {
		t.Errorf("parent collision: %v", err)
	}
}

func TestCompletionInstallDoesNotOverwriteFileWithTrailingSlash(t *testing.T) {
	writeCompletionConfig(t, []byte("{}"))
	path := filepath.Join(os.Getenv("HOME"), "existing.d")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := installCompletion("bash", "~/existing.d/"); err == nil {
		t.Error("accepted a regular file as a directory")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
		t.Errorf("overwrote existing file: %v", err)
	}
}

func TestCompletionInstallFailure(t *testing.T) {
	writeCompletionConfig(t, []byte("{}"))
	dir := t.TempDir()
	target := filepath.Join(dir, "_homepodctl")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	_, err := installCompletion("zsh", dir)
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != target || !strings.Contains(err.Error(), "write completion") {
		t.Errorf("destination collision: %v", err)
	}
}

func TestCompletionFailureBeforeWriting(t *testing.T) {
	writeCompletionConfig(t, []byte("{"))
	dir := t.TempDir()
	target := filepath.Join(dir, "existing.sh")
	if err := os.WriteFile(target, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := installCompletion("bash", target); err == nil {
		t.Fatal("expected parse error")
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "keep" {
		t.Errorf("existing script changed: %v", err)
	}

	for _, cfg := range []string{`{"defaults":{"rooms":["A\tB"]}}`, `{"aliases":{"x":{"playlist":"A\tB"}}}`} {
		writeCompletionConfig(t, []byte(cfg))
		dest := filepath.Join(dir, "new")
		if _, err := installCompletion("fish", dest); err == nil || !strings.Contains(err.Error(), "tab") {
			t.Errorf("Fish candidate: %v", err)
		}
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Errorf("created directory before validation: %v", err)
		}
	}
}
