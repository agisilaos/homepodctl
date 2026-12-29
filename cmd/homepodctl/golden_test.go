package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoldenHelpRun(t *testing.T) {
	got := captureStdout(t, func() { cmdHelp([]string{"run"}) })
	assertGolden(t, "help_run.txt", got)
}

func TestHelpDocumentationSnapshots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	manifest, err := os.ReadFile(filepath.Join("..", "..", "scripts", "help-snapshots.txt"))
	if err != nil {
		t.Fatal(err)
	}
	topics := make(map[string]bool)
	for _, line := range strings.Split(string(manifest), "\n") {
		file, args, _ := strings.Cut(line, "\t")
		command, topic := strings.CutPrefix(args, "help ")
		if !topic || strings.HasPrefix(file, "#") {
			continue
		}
		topics[command] = true
		t.Run(command, func(t *testing.T) {
			got := captureStdout(t, func() { cmdHelp([]string{command}) })
			got = strings.ReplaceAll(got, home+"/", "~/")
			path := filepath.Join("..", "..", "docs", "help", file)
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Fatalf("help differs from %s; run: scripts/update-help.sh\ngot:\n%s", path, got)
			}
		})
	}
	commands := append(sortedKeys(commandFlagSpecs), sortedKeys(commandFlagAliases)...)
	for _, command := range commands {
		root, child, nested := strings.Cut(command, " ")
		if root == "version" || root == "help" {
			continue
		}
		if !topics[root] {
			t.Errorf("missing help snapshot for %s", root)
		}
		if root == "plan" {
			continue // Only "help plan" is supported.
		}
		for _, flag := range []string{"--help", "-h"} {
			if !wantsOfflineHelp(root, []string{flag}) || (nested && !wantsOfflineHelp(root, []string{child, flag})) {
				t.Errorf("missing offline help for %s %s", command, flag)
			}
		}
	}
}

func TestGoldenCompletionBash(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	got, err := completionScript("bash")
	if err != nil {
		t.Fatalf("completionScript(bash): %v", err)
	}
	assertGolden(t, "completion_bash.txt", got)
}

func TestGoldenCompletionZsh(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	got, err := completionScript("zsh")
	if err != nil {
		t.Fatalf("completionScript(zsh): %v", err)
	}
	assertGolden(t, "completion_zsh.txt", got)
}

func TestGoldenCompletionFish(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	got, err := completionScript("fish")
	if err != nil {
		t.Fatalf("completionScript(fish): %v", err)
	}
	assertGolden(t, "completion_fish.txt", got)
}

func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir golden dir: %v", err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
	}
	wantBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", path, err)
	}
	want := string(wantBytes)
	if got != want {
		t.Fatalf("golden mismatch for %s\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}
