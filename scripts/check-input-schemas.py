"""Optional draft 2020-12 checks. See docs/schemas/README.md for dependencies."""

from pathlib import Path
import subprocess
import tempfile

import yaml

from schema_checks import decode_json, schema_validator

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"


def load(path):
    return decode_json(path.read_text(encoding="utf-8"), path)


def check_saved_configs(cli, home, validator):
    cli("config-init")
    path = Path(decode_json(cli("config", "validate", "--json"), "config validate")["path"])
    if home not in path.resolve().parents:
        raise ValueError(f"Config outside temporary home: {path}")
    validator.validate(load(path))

    def edit(key, expected, *args):
        cli("config", "set", key, *args)
        saved = load(path)
        validator.validate(saved)
        value = decode_json(cli("config", "get", key, "--json"), key)
        actual = value["value"]
        if value["path"] != key or type(actual) is not type(expected) or actual != expected:
            raise ValueError(f"Expected {key} = {expected!r}, got {value!r}")

    edit("aliases.focus.shuffle", False, "false")
    edit("aliases.focus.volume", 0, "0")
    edit("aliases.focus.shuffle", None, "null")
    edit("aliases.focus.volume", None, "null")
    rooms = ["Home Office", "Kitchen"]
    edit("defaults.rooms", rooms, *rooms)
    aliases = decode_json(cli("aliases", "--json"), "aliases")
    if len(aliases) != 1 or aliases[0]["name"] != "focus" or aliases[0]["rooms"] != rooms:
        raise ValueError(f"Unexpected inherited rooms: {aliases}")
    edit("aliases.focus.playlist", "--help", "--help")
    edit("defaults.playlistId", "0012", "0012")
    edit("native.playlists.Home Office.Deep Focus", "Start Focus", "Start Focus")
    edit("native.volumeShortcuts.Home Office.0", "Mute", "Mute")

    before = path.read_bytes()
    cli("config", "set", "defaults.volume", "101", code=2)
    if path.read_bytes() != before:
        raise ValueError("A rejected volume edit changed the config")


def check_presets(cli, validator):
    presets = sorted((DOCS / "automation" / "presets").glob("*.yaml"))
    if not presets:
        raise ValueError("No automation presets found")
    for preset in presets:
        documented = yaml.safe_load(preset.read_text(encoding="utf-8"))
        validator.validate(documented)
        generated = yaml.safe_load(cli("automation", "init", "--preset", preset.stem))
        validator.validate(generated)
        if generated != documented:
            raise ValueError(f"Generated preset differs from {preset}")

    name = "Morning: coffee #1"
    output = cli("automation", "init", "--preset", "morning", "--name", name, "--json")
    envelope = decode_json(output, "automation init")
    routine = yaml.safe_load(envelope["content"])
    validator.validate(routine)
    if envelope["name"] != name or routine["name"] != name:
        raise ValueError("Preset name changed during YAML serialization")
    return len(presets)


def check_cli(home, validators):
    binary = home / "homepodctl"
    subprocess.run(["go", "build", "-o", binary, "./cmd/homepodctl"], cwd=ROOT, check=True)
    env = dict(HOME=str(home), XDG_CONFIG_HOME=str(home), PATH=str(home))

    def cli(*args, code=0):
        result = subprocess.run(
            [binary, *args], env=env, cwd=home, input="", text=True, capture_output=True, timeout=15,
        )
        if result.returncode != code:
            raise ValueError(f"{args}: exit {result.returncode}, expected {code}: {result.stderr}")
        return result.stdout

    check_saved_configs(cli, home, validators["config"])
    return check_presets(cli, validators["automation"])


def main():
    validators = {}
    for kind in ("config", "automation"):
        schema = load(DOCS / "schemas" / (kind + ".schema.json"))
        validators[kind] = schema_validator(schema, kind)
        for example in schema["examples"]:
            validators[kind].validate(example)

    cases = load(ROOT / "cmd/homepodctl/testdata/authoring.json")
    for case in cases:
        validator = validators[case["kind"]]
        if case["editor"]:
            validator.validate(case["value"])
        elif validator.is_valid(case["value"]):
            raise ValueError("Schema accepted " + case["name"])
    with tempfile.TemporaryDirectory() as tmp:
        count = check_cli(Path(tmp).resolve(), validators)
    print(f"Checked both input schemas, examples, saved configs, {count} presets and {len(cases)} cases")


if __name__ == "__main__":
    main()
