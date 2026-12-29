"""Optional draft 2020-12 checks. See docs/schemas/README.md for dependencies."""

import json
import os
from pathlib import Path
import subprocess
import tempfile

import yaml
from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"


def load(path):
    return json.loads(path.read_text(encoding="utf-8"))


def check_saved_configs(validator):
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "homepodctl"
        subprocess.run(["go", "build", "-o", binary, "./cmd/homepodctl"], cwd=ROOT, check=True)

        def cli(*args):
            env = dict(os.environ, HOME=tmp, XDG_CONFIG_HOME=tmp, PATH=tmp)
            return subprocess.check_output([binary, *args], env=env)

        cli("config-init")
        path = Path(json.loads(cli("config", "validate", "--json"))["path"])
        validator.validate(load(path))
        cli("config", "set", "aliases.focus.shuffle", "false")
        cli("config", "set", "aliases.focus.volume", "0")
        validator.validate(load(path))


def main():
    validators = {}
    for kind in ("config", "automation"):
        schema = load(DOCS / "schemas" / (kind + ".schema.json"))
        Draft202012Validator.check_schema(schema)
        validators[kind] = Draft202012Validator(schema)
        for example in schema["examples"]:
            validators[kind].validate(example)

    check_saved_configs(validators["config"])
    presets = sorted((DOCS / "automation" / "presets").glob("*.yaml"))
    if not presets:
        raise ValueError("No automation presets found")
    for preset in presets:
        validators["automation"].validate(yaml.safe_load(preset.read_text(encoding="utf-8")))

    cases = load(ROOT / "cmd/homepodctl/testdata/authoring.json")
    for case in cases:
        validator = validators[case["kind"]]
        if case["editor"]:
            validator.validate(case["value"])
        elif validator.is_valid(case["value"]):
            raise ValueError("Schema accepted " + case["name"])
    print(f"Checked both input schemas, examples, saved configs, {len(presets)} presets and {len(cases)} cases")


if __name__ == "__main__":
    main()
