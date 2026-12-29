package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/agisilaos/homepodctl/internal/native"
)

type inputSchema struct {
	Properties map[string]json.RawMessage
	Defs       map[string]inputSchema `json:"$defs"`
	Examples   []json.RawMessage
}

func readAuthoringJSON(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func checkInputFields(t *testing.T, model any, schemas ...inputSchema) {
	t.Helper()
	typ := reflect.TypeOf(model)
	var want []string
	for i := range typ.NumField() {
		tags := typ.Field(i).Tag
		field, _, _ := strings.Cut(tags.Get("json"), ",")
		if yamlName, _, _ := strings.Cut(tags.Get("yaml"), ","); yamlName != "" && yamlName != field {
			t.Errorf("%v JSON field %q differs from YAML %q", typ, field, yamlName)
		}
		want = append(want, field)
	}
	slices.Sort(want)
	fields := map[string]bool{}
	for _, schema := range schemas {
		if len(schema.Properties) == 0 {
			t.Fatalf("missing schema properties for %v", typ)
		}
		for key := range schema.Properties {
			fields[key] = true
		}
	}
	if got := sortedKeys(fields); !slices.Equal(got, want) {
		t.Errorf("%v schema fields %v, want %v", typ, got, want)
	}
}

func validateAuthoredInput(kind string, data []byte) error {
	switch kind {
	case "config":
		var cfg native.Config
		if err := json.Unmarshal(data, &cfg); err != nil {
			return err
		}
		if issues := validateConfigValues(&cfg); len(issues) > 0 {
			return fmt.Errorf("config: %v", issues)
		}
		return nil
	case "automation":
		doc, err := parseAutomationBytes(data)
		if err != nil {
			return err
		}
		return validateAutomation(doc)
	default:
		return fmt.Errorf("unexpected input kind %q", kind)
	}
}

func TestAuthoringSchemas(t *testing.T) {
	for _, kind := range []string{"config", "automation"} {
		var schema inputSchema
		readAuthoringJSON(t, "../../docs/schemas/"+kind+".schema.json", &schema)
		defs := schema.Defs
		if kind == "config" {
			checkInputFields(t, native.Config{}, schema)
			checkInputFields(t, native.DefaultsConfig{}, defs["defaults"])
			checkInputFields(t, native.Alias{}, defs["alias"])
			checkInputFields(t, native.NativeConfig{}, defs["native"])
		} else {
			checkInputFields(t, automationFile{}, schema)
			checkInputFields(t, automationDefaults{}, defs["defaults"])
			checkInputFields(t, automationStep{}, defs["out.set"], defs["play"], defs["volume.set"], defs["wait"], defs["transport"])
		}
		if len(schema.Examples) == 0 {
			t.Errorf("%s has no examples", kind)
		}
		for i, data := range schema.Examples {
			if err := validateAuthoredInput(kind, data); err != nil {
				t.Errorf("%s example %d: %v", kind, i, err)
			}
		}
	}
}

// The optional editor check reads the same fixtures, with a separate verdict.
// Keep existing runtime acceptance explicit when the schema is stricter.
func TestAuthoredInputCompatibility(t *testing.T) {
	var cases []struct {
		Name, Kind string
		Runtime    bool
		Value      json.RawMessage
	}
	readAuthoringJSON(t, "testdata/authoring.json", &cases)
	if len(cases) == 0 {
		t.Fatal("missing authoring cases")
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			err := validateAuthoredInput(tc.Kind, tc.Value)
			if (err == nil) != tc.Runtime {
				t.Errorf("want valid=%v, got %v for %s", tc.Runtime, err, tc.Value)
			}
		})
	}
}
