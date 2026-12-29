package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/native"
)

func TestCompletionLiteralEncoding(t *testing.T) {
	words := []string{"", "two words", "\t", "月", `'\''\\'`, `a\b`, "'", "tail\\"}
	var shell, fish []string
	for _, word := range words {
		if shellStringLiteral(word) != shellArrayLiteral([]string{word}) || fishStringLiteral(word) != fishArrayLiteral([]string{word}) {
			t.Errorf("single-word quoting differs for %q", word)
		}
		shell = append(shell, "'"+strings.ReplaceAll(word, "'", `'\''`)+"'")
		fish = append(fish, "'"+strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(word)+"'")
	}
	for i := 0; i <= len(words); i++ {
		if got, want := shellArrayLiteral(words[:i]), strings.Join(shell[:i], " "); got != want {
			t.Errorf("shell: %q, want %q", got, want)
		}
		if got, want := fishArrayLiteral(words[:i]), strings.Join(fish[:i], " "); got != want {
			t.Errorf("fish: %q, want %q", got, want)
		}
	}
}

func TestCompletionRenderIsolation(t *testing.T) {
	first := native.Alias{Rooms: []string{"B", "A"}, Playlist: "{{CONTEXTS}}"}
	second := native.Alias{Rooms: []string{"{{BOOLEAN_WORDS}}"}, Playlist: "Today's mix"}
	cfg := &native.Config{Aliases: map[string]native.Alias{"play": first, "{{VALUE_GROUPS}}": second}}
	reverse := &native.Config{Aliases: map[string]native.Alias{"{{VALUE_GROUPS}}": second, "play": first}}
	for _, shell := range completionShells() {
		t.Run(shell, func(t *testing.T) {
			values := completionData(cfg)
			want := completionData(reverse)
			script, err := renderCompletion(shell, values)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(values, want) {
				t.Fatalf("render mutated values: %+v vs %+v", values, want)
			}
			other, err := renderCompletion(shell, want)
			if err != nil || other != script {
				t.Fatalf("render depends on map order: %v", err)
			}
			for _, literal := range []string{"{{CONTEXTS}}", "{{BOOLEAN_WORDS}}", "{{VALUE_GROUPS}}"} {
				if !strings.Contains(script, literal) {
					t.Errorf("lost literal %q", literal)
				}
			}
		})
	}
}

func TestCompletionCommandTree(t *testing.T) {
	v := newCompletionVocabulary(completionValues{})
	children := map[string][]string{}
	for _, c := range v.contexts {
		children[c.name] = c.children
	}
	if !slices.Equal(children["plan"], sortedKeys(planTargetSubcommands)) {
		t.Fatalf("plan targets: %q", children["plan"])
	}
	for command, child := range planTargetSubcommands {
		path := "plan " + command
		var want []string
		if child != "" {
			want = []string{child}
		}
		if got, ok := children[path]; !ok || !slices.Equal(got, want) {
			t.Errorf("%s children: %q, want %q", path, got, want)
		}
	}
	for alias, canonical := range commandFlagAliases {
		for _, path := range []string{alias, canonical} {
			if _, ok := children[path]; !ok || !slices.Contains(v.groups["commands"], path) {
				t.Errorf("no root context for %q", path)
			}
		}
	}
}
