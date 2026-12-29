"""Check actual CLI responses with draft 2020-12. See docs/output.md."""

import json
from pathlib import Path
import shutil
import subprocess
import tempfile

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[1]

# A custom osascript on PATH selects the script reader instead of Apple Events.
# Only these three read operations are expected. Never execute submitted scripts.
MUSIC = r"""#!/bin/sh
script=$(/bin/cat)
case "$script" in
  *'player state as text'*)
    if [ "$MUSIC_FAIL" = 1 ]; then echo "fixture failure" >&2; exit 1; fi
    printf 'playing\t0\tfalse\toff\tFocus\tA\tTrack\tArtist\tAlbum\t120\tB\n' ;;
  *'every AirPlay device'*)
    echo '[{"name":"Office","kind":"HomePod","available":true,"selected":true,"active":true,"volume":42,"networkAddress":"192.0.2.1","persistentID":"ID"}]' ;;
  *'every user playlist'*)
    echo '[{"persistentID":"A","name":"Focus","smart":true,"genius":false}]' ;;
  *) echo unexpected >> "$HOME/unexpected"; exit 1 ;;
esac
"""

SHORTCUTS = r"""#!/bin/sh
echo "$*" >> "$HOME/shortcuts.log"
echo "fixture shortcut failure" >&2
exit 1
"""


def require(condition, message):
    if not condition:
        raise ValueError(message)


def check_outputs(home):
    binary = home / "homepodctl"
    subprocess.run(["go", "build", "-o", binary, "./cmd/homepodctl"], cwd=ROOT, check=True)
    for name, script in (("osascript", MUSIC), ("shortcuts", SHORTCUTS)):
        stub = home / name
        stub.write_text(script, encoding="utf-8")
        stub.chmod(0o700)

    def cli(*args, code=0, stdin="", fail=False):
        env = dict(HOME=str(home), XDG_CONFIG_HOME=str(home), PATH=str(home), MUSIC_FAIL=str(int(fail)))
        for tool in ("osascript", "shortcuts"):
            require(shutil.which(tool, path=env["PATH"]) == str(home / tool), f"Missing stub for {tool}")
        result = subprocess.run(
            [binary, *args, "--json"], cwd=home, env=env, input=stdin,
            text=True, capture_output=True, timeout=15,
        )
        require(result.returncode == code, f"{args}: exit {result.returncode}, expected {code}: {result.stderr}")
        require(not (home / "unexpected").exists(), f"Unexpected Music command in {args}")
        return result

    def stdout(*args):
        return json.loads(cli(*args).stdout)

    validators = {}
    for name in stdout("schema")["schemas"]:
        envelope = stdout("schema", name)
        require(envelope["name"] == name, f"Wrong schema for {name}")
        schema = envelope["schema"]
        Draft202012Validator.check_schema(schema)
        validators[name] = Draft202012Validator(schema)

    exercised = set()
    count = 0

    def validate(name, value):
        nonlocal count
        validators[name].validate(value)
        exercised.add(name)
        count += 1
        return value

    def check(name, *args, **options):
        result = cli(*args, **options)
        if name == "status-result" and result.returncode:
            require(result.stderr, "Missing status failure diagnostic")
        if result.stderr:
            error = validate("error-response", json.loads(result.stderr))["error"]
            require(error["exitCode"] == result.returncode != 0, f"Exit mismatch for {args}")
        if name == "error-response":
            require(result.stderr and not result.stdout, f"Expected only stderr for {args}")
            return error
        return validate(name, json.loads(result.stdout))

    config = Path(check("config-validation", "config", "validate")["path"])
    require(home in config.resolve().parents, "Config outside temporary home")
    setup = check("setup-result", "setup", "--no-input")
    require(setup["ok"], "Fixture setup failed")
    require(check("doctor-report", "doctor")["ok"], "Fixture doctor failed")
    require(check("status-result", "now")["ok"], "Fixture status failed")
    require(not check("status-result", "status", code=4, fail=True)["ok"], "Missing failed snapshot")
    require("networkAddress" not in check("devices", "devices")[0], "Unexpected network address")
    network = check("devices", "out", "list", "--include-network")
    require(network[0]["networkAddress"] == "192.0.2.1", "Missing opted-in network address")
    require(check("playlists", "playlists", "--query", "FOC")[0]["persistentID"] == "A", "Missing match")
    require(check("playlists", "playlists", "--query", "none") == [], "Expected no matches")

    config.write_text(json.dumps({
        "defaults": {"backend": "airplay", "rooms": ["Office"], "shuffle": False},
        "aliases": {"desk": {}},
        "native": {"playlists": {"Office": {"Focus": "Demo"}}},
    }), encoding="utf-8")
    alias = check("aliases", "aliases")[0]
    require(alias["rooms"] == ["Office"] and alias["target"] == "", "Wrong inherited alias")
    for key, expected in (("volume", None), ("rooms", ["Office"]), ("backend", "airplay"), ("shuffle", False)):
        value = check("config-value", "config", "get", "defaults." + key)["value"]
        require(value == expected and type(value) is type(expected), f"Wrong config value for {key}")

    action = check("action-result", "play", "Focus", "--volume", "0", "--shuffle=false", "--dry-run")
    require(action["volume"] == 0 and action["shuffle"] is False, "Missing explicit settings")
    wrapped = check("plan-response", "plan", "play", "Focus")
    validate("action-result", wrapped["plan"])
    routine = check("automation-init", "automation", "init", "--preset", "focus")["content"]
    check("automation-result", "automation", "validate", "-f", "-", stdin=routine)
    preview = check("plan-response", "plan", "automation", "run", "-f", "-", stdin=routine)
    validate("automation-result", preview["plan"])

    failure = json.dumps({
        "version": "1", "name": "fixture", "defaults": {"backend": "native", "rooms": ["Office"]},
        "steps": [{"type": "play", "query": "Focus"}, {"type": "play", "query": "Focus"}],
    })
    run = check("automation-result", "automation", "run", "-f", "-", stdin=failure, code=1)
    require(not run["ok"] and run["steps"][0]["error"] and run["steps"][1]["skipped"], "Wrong failed step")
    require((home / "shortcuts.log").read_text().splitlines() == ["run Demo"], "Unexpected Shortcut calls")

    usage = check("error-response", "schema", "unknown", code=2)
    require(usage["code"] == "USAGE_ERROR", "Wrong usage error code")
    backend = check("error-response", "native-run", "--shortcut", "Demo", code=4)
    require(backend["code"] == "OUTCOME_UNCERTAIN", "Unexpected Shortcut error code")
    config.write_text('{"defaults":{"volume":101}}', encoding="utf-8")
    level = check("config-value", "config", "get", "defaults.volume")
    require(level["value"] == 101, "Missing integer config value")
    require(check("config-validation", "config", "validate", code=3)["errors"], "Missing config issues")
    warning = check("doctor-report", "doctor")
    require(warning["ok"] and any(c["name"] == "config" and c["status"] == "warn"
                                  for c in warning["checks"]), "Expected config warning")
    config.write_text("{", encoding="utf-8")
    require(not check("doctor-report", "doctor", code=1)["ok"], "Expected failing doctor")
    malformed = check("error-response", "config", "validate", code=3)
    require(malformed["code"] == "CONFIG_ERROR", "Wrong malformed config error code")
    require(exercised == validators.keys(), f"Untested schemas: {validators.keys() - exercised}")
    print(f"Checked {len(validators)} output schemas and {count} payloads")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        check_outputs(Path(tmp).resolve())
