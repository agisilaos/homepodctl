package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/music"
)

func TestDeviceFallbackRedactsNetworkAddress(t *testing.T) {
	dir := t.TempDir()
	const script = `#!/bin/sh
printf '%s\n' '[{"name":"Living\tRoom\nWest","kind":"HomePod","available":true,"selected":false,"active":true,"volume":42,"networkAddress":"EXAMPLE_ADDRESS","persistentID":"ID"}]'
`
	if err := os.WriteFile(filepath.Join(dir, "osascript"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, include := range []bool{false, true} {
		args := []string{"--json"}
		if include {
			args = append(args, "--include-network")
		}
		out := captureStdout(t, func() { cmdDevices(t.Context(), args) })
		var devices []music.AirPlayDevice
		if err := json.Unmarshal([]byte(out), &devices); err != nil || len(devices) != 1 || devices[0].Name != "Living\tRoom\nWest" || devices[0].PersistentID != "ID" || strings.Contains(out, "EXAMPLE_ADDRESS") != include {
			t.Fatalf("include=%t: %s (%v)", include, out, err)
		}
	}
}
