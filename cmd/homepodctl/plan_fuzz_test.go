package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func FuzzPlanOwnership(f *testing.F) {
	targets := []struct{ command, sub, option string }{
		{"run", "", ""}, {"play", "", "--playlist"}, {"volume", "", "--room"}, {"vol", "", "--room"}, {"native-run", "", "--shortcut"}, {"out", "set", "--room"}, {"automation", "run", "-f"},
	}
	for i, value := range []string{"--help", "--json=false", "--dry-run", "false", "--json", "--", "-f"} {
		f.Add(byte(i), value, i%2 == 0)
	}
	f.Fuzz(func(t *testing.T, index byte, value string, jsonOut bool) {
		target := targets[int(index)%len(targets)]
		var args []string
		if target.sub != "" {
			args = append(args, target.sub)
		}
		if target.option != "" {
			args = append(args, target.option, value)
		}
		args = append(args, "--", value, "--json=false")
		outer := append([]string{"--json=" + strconv.FormatBool(jsonOut), target.command}, args...)
		mode, pos, err := parsePlanArgs(outer)
		if err != nil || mode != jsonOut || !slices.Equal(pos, outer[1:]) || wantsJSONErrors(append([]string{"plan"}, outer...)) != jsonOut {
			t.Fatalf("plan %q: json=%v, target=%q, err=%v", outer, mode, pos, err)
		}
		// Leave spare capacity so in-place append on either path is observable.
		storage := append(slices.Clone(args), "sentinel", "sentinel")
		before := slices.Clone(storage)
		command, normalized, err := normalizePlanTarget(target.command, storage[:len(args)])
		if err != nil || command != target.command || !slices.Equal(storage, before) {
			t.Fatalf("normalize %q: %v, input=%q", target, err, storage)
		}
		_, twice, err := normalizePlanTarget(command, normalized)
		if err != nil || !slices.Equal(normalized, twice) {
			t.Fatalf("second pass %q -> %q: %v", normalized, twice, err)
		}
		leaf, tail := commandLeaf(command, normalized)
		flags, literal, help, err := parseCommandArgs(leaf, tail)
		if help || err != nil || !slices.Equal(literal, []string{value, "--json=false"}) {
			t.Fatalf("%q: literal=%q help=%t err=%v", normalized, literal, help, err)
		}
		for _, key := range []string{"json", "dry-run"} {
			if enabled, present, err := flags.boolStrict(key); !enabled || !present || err != nil {
				t.Fatalf("missing --%s in %q", key, normalized)
			}
		}
		if key := strings.TrimLeft(target.option, "-"); key != "" && !slices.Equal(flags.strings(key), []string{value}) {
			t.Fatalf("lost %s value in %q", key, normalized)
		}
		storage[len(args)-3] = "--dry-run=invalid"
		before = slices.Clone(storage)
		if _, _, err := normalizePlanTarget(command, storage[:len(args)]); err == nil || !slices.Equal(storage, before) {
			t.Fatalf("bad flag accepted or input changed: %q", storage)
		}
	})
}
