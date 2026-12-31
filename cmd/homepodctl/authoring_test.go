package main

import (
	"bytes"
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
	Required             []string
	AdditionalProperties json.RawMessage
	Properties           map[string]json.RawMessage
	Defs                 map[string]inputSchema `json:"$defs"`
	Examples             []json.RawMessage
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
			checkStepSchemas(t, schema)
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

// The union of fields alone cannot detect a property moved to the wrong step.
func checkStepSchemas(t *testing.T, schema inputSchema) {
	t.Helper()
	// Each entry lists the allowed fields, then the unconditionally required fields.
	stepsByName := map[string]struct{ allowed, required string }{
		"out.set":    {"rooms type", "rooms type"},
		"play":       {"playlistId query type", "type"},
		"volume.set": {"rooms type value", "type value"},
		"wait":       {"state timeout type", "state timeout type"},
		"transport":  {"action type", "action type"},
	}
	var steps struct {
		Items struct {
			OneOf []struct {
				Ref string `json:"$ref"`
			}
		}
	}
	if err := json.Unmarshal(schema.Properties["steps"], &steps); err != nil {
		t.Fatal(err)
	}
	var refs, wantRefs []string
	for _, option := range steps.Items.OneOf {
		refs = append(refs, option.Ref)
	}
	for _, name := range sortedKeys(stepsByName) {
		wantRefs = append(wantRefs, "#/$defs/"+name)
	}
	slices.Sort(refs)
	if !slices.Equal(refs, wantRefs) {
		t.Errorf("step references %q, want %q", refs, wantRefs)
	}
	for name, rule := range stepsByName {
		def := schema.Defs[name]
		props := def.Properties
		if got := sortedKeys(props); !slices.Equal(got, strings.Fields(rule.allowed)) {
			t.Errorf("%s properties %q, want %s", name, got, rule.allowed)
		}
		required := slices.Clone(def.Required)
		slices.Sort(required)
		if !slices.Equal(required, strings.Fields(rule.required)) {
			t.Errorf("%s required fields %q, want %s", name, required, rule.required)
		}
		if string(def.AdditionalProperties) != "false" {
			t.Errorf("%s must reject unknown fields", name)
		}
		var discriminator struct{ Const string }
		if err := json.Unmarshal(props["type"], &discriminator); err != nil || discriminator.Const != name {
			t.Errorf("%s type must be fixed to %q, got %s", name, name, props["type"])
		}
	}
}

// The optional editor check reads the same fixtures, with a separate verdict.
// Keep existing runtime acceptance explicit when the schema is stricter.
func TestAuthoredInputCompatibility(t *testing.T) {
	var cases []json.RawMessage
	readAuthoringJSON(t, "testdata/authoring.json", &cases)
	if len(cases) == 0 {
		t.Fatal("missing authoring cases")
	}
	// A broken fixture must not count as an expected runtime rejection.
	seen := make(map[string]bool)
	for i, raw := range cases {
		var tc struct {
			Name, Kind      string
			Editor, Runtime *bool
			Value           json.RawMessage
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&tc); err != nil {
			t.Errorf("case %d: %v", i, err)
			continue
		}
		if strings.TrimSpace(tc.Name) == "" || seen[tc.Name] {
			t.Errorf("case %d: empty or duplicate name %q", i, tc.Name)
			continue
		}
		seen[tc.Name] = true
		if tc.Kind != "config" && tc.Kind != "automation" {
			t.Errorf("%s: unknown kind %q", tc.Name, tc.Kind)
			continue
		}
		if tc.Editor == nil || tc.Runtime == nil || tc.Value == nil {
			t.Errorf("%s: explicit editor, runtime and value fields required", tc.Name)
			continue
		}
		t.Run(tc.Name, func(t *testing.T) {
			err := validateAuthoredInput(tc.Kind, tc.Value)
			if (err == nil) != *tc.Runtime {
				t.Errorf("want valid=%v, got %v for %s", *tc.Runtime, err, tc.Value)
			}
		})
	}
}
