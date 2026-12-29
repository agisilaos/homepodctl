package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

type schemaEnvelope struct {
	Name   string         `json:"name"`
	Schema map[string]any `json:"schema"`
}

type schemaIndex struct {
	Schemas []string `json:"schemas"`
}

func schemaNames() []string { return slices.Sorted(maps.Keys(cliSchemas)) }

func cmdSchema(args []string) {
	flags, pos, err := parseArgs("schema", args)
	if err != nil {
		die(err)
	}
	jsonOut, _, err := parseOutputFlags(flags)
	if err != nil {
		die(err)
	}
	if len(pos) > 1 {
		die(usageErrf("usage: homepodctl schema [<name>] [--json]"))
	}

	if len(pos) == 0 {
		names := schemaNames()
		if jsonOut {
			writeJSON(schemaIndex{Schemas: names})
			return
		}
		fmt.Fprintln(checkedOutput{os.Stdout}, "Available schemas:")
		for _, name := range names {
			fmt.Fprintf(checkedOutput{os.Stdout}, "- %s\n", name)
		}
		return
	}

	name := strings.TrimSpace(pos[0])
	schema, ok := cliSchemas[name]
	if !ok {
		die(usageErrf("unknown schema %q (expected %s)", name, strings.Join(schemaNames(), ", ")))
	}
	if jsonOut {
		writeJSON(schemaEnvelope{Name: name, Schema: schema})
		return
	}
	fmt.Fprintf(checkedOutput{os.Stdout}, "schema=%s\n", name)
	writeJSON(schema)
}
