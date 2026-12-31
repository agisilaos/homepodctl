"""Check actual CLI responses with draft 2020-12. See docs/output.md."""

import json
from pathlib import Path
import shutil
import subprocess
import tempfile

from schema_checks import decode_json, schema_validator

ROOT = Path(__file__).resolve().parents[1]

# A custom osascript on PATH selects the script reader instead of Apple Events.
# Only these three read operations are expected. Never execute submitted scripts.
MUSIC = r"""#!/bin/sh
echo read >> "$HOME/music.log"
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


def check_action_plans(check):
    def plan(command, *args):
        wrapper = check("plan-response", "plan", command, *args)
        require(wrapper["command"] == command, f"Wrong plan command for {command}")
        action = wrapper["plan"]
        expected = "out.set" if command == "out" else command
        require(action["action"] == expected and action["ok"] and action["dryRun"],
                f"Expected a successful {expected} preview")
        return action

    settings = plan("run", "desk")
    require(settings["rooms"] == ["Office"] and not any(
        key in settings for key in ("playlist", "playlistId", "shortcut")
    ), "Settings-only alias acquired a playback target")
    require(plan("run", "pinned")["playlistId"] == "0042", "Lost alias pin")
    direct = plan("run", "direct")
    require(direct["shortcut"] == "Demo" and "volume" not in direct, "Wrong Shortcut precedence")
    shortcut = plan("native-run", "--shortcut", "--json")
    require(shortcut["shortcut"] == "--json", "Consumed the Shortcut name as an option")
    route = plan("out", "set", "--room", "A", "--room", "B", "--room", "A")
    require(route["rooms"] == ["A", "B", "A"], "Changed route order or repetition")
    mute = plan("volume", "0", "Kitchen")
    require(mute["volume"] == 0 and mute["rooms"] == ["Kitchen"], "Lost explicit mute target")
    require(plan("vol", "100")["volume"] == 100, "Wrong maximum volume")
    require(plan("play")["playlistId"] == "0012", "Lost the default ID")
    native = plan("play", "--backend", "native", "--playlist-id", "P")
    require(native["backend"] == "native" and native["playlistId"] == "P", "Lost native ID")
    level = plan("volume", "30", "--backend", "native")
    require(level["backend"] == "native" and level["rooms"] == ["Office"], "Wrong native rooms")


def check_preview_errors(check):
    invalid = check("error-response", "run", "invalid", "--dry-run", code=1)
    require(invalid["code"] == "GENERIC_ERROR" and "persistent ID" in invalid["message"],
            "Expected invalid alias pin diagnostic")
    for args in (
        ("run", "missing", "--dry-run"),
        ("config", "get", "defaults.missing"),
        ("play", "Mix", "--playlist-id", "A", "--dry-run"),
    ):
        error = check("error-response", *args, code=2)
        require(error["code"] == "USAGE_ERROR", f"Expected usage error for {args}")

    for source, field in (("{", "stdin"), ('{"version":"2"}', "version")):
        error = check("error-response", "automation", "validate", "-f", "-", stdin=source, code=3)
        require(error["code"] == "AUTOMATION_VALIDATION_ERROR" and field in error["message"],
                f"Wrong automation diagnostic for {source}")


def check_routine_plans(check):
    source = json.dumps({
        "name": "preview", "version": "1",
        "defaults": {"rooms": ["Office"], "volume": 0, "shuffle": False},
        "steps": [
            {"type": "out.set", "rooms": ["Office"]},
            {"type": "play", "query": "Focus"},
            {"type": "volume.set", "rooms": ["Kitchen"], "value": 20},
            {"type": "wait", "state": " playing ", "timeout": "1.50s"},
            {"type": "transport", "action": "stop"},
        ],
    })
    preview = check("automation-result", "automation", "plan", "-f", "-", stdin=source)
    require(preview["mode"] == "plan" and preview["ok"], "Expected a successful automation plan")
    steps = preview["steps"]
    require([s["type"] for s in steps] == ["out.set", "play", "volume.set", "wait", "transport"],
            "Changed step order")
    play = steps[1]["resolved"]
    require(play["volume"] == 0 and play["shuffle"] is False, "Lost explicit defaults")
    require(steps[2]["resolved"]["rooms"] == ["Kitchen"], "Lost the volume room override")
    wait = steps[3]["resolved"]
    require(wait["state"] == "playing" and wait["timeout"] == "1.50s", "Wrong wait parameters")

    dry = check("automation-result", "automation", "run", "-f", "-", "--dry-run", stdin=source)
    nested = check("plan-response", "plan", "automation", "run", "-f", "-", stdin=source)["plan"]
    for result in (dry, nested):
        require(result["mode"] == "dry-run" and result["steps"] == steps, "Dry-run steps differ from plan")
        require(result.get("durationMs", 0) == 0 and all(s["durationMs"] == 0 for s in result["steps"]),
                "A dry run reported execution time")

    # Each invocation stamps its own start and end times.
    def recipe(result):
        return {k: v for k, v in result.items() if k not in ("startedAt", "endedAt")}

    require(recipe(dry) == recipe(nested), "Wrapped automation differs from direct dry run")


def check_outputs(home):
    binary = home / "homepodctl"
    subprocess.run(["go", "build", "-o", binary, "./cmd/homepodctl"], cwd=ROOT, check=True)
    for name, script in (("osascript", MUSIC), ("shortcuts", SHORTCUTS)):
        stub = home / name
        stub.write_text(script, encoding="utf-8")
        stub.chmod(0o700)

    def backend_log_sizes():
        return tuple(path.stat().st_size if path.exists() else 0
                     for path in (home / "music.log", home / "shortcuts.log"))

    def cli(*args, code=0, stdin="", fail=False):
        before = backend_log_sizes()
        env = dict(HOME=str(home), XDG_CONFIG_HOME=str(home), PATH=str(home), MUSIC_FAIL=str(int(fail)))
        for tool in ("osascript", "shortcuts"):
            require(shutil.which(tool, path=env["PATH"]) == str(home / tool), f"Missing stub for {tool}")
        result = subprocess.run(
            [binary, *args, "--json"], cwd=home, env=env, input=stdin,
            text=True, capture_output=True, timeout=15,
        )
        require(result.returncode == code, f"{args}: exit {result.returncode}, expected {code}: {result.stderr}")
        require(not (home / "unexpected").exists(), f"Unexpected Music command in {args}")
        if args[0] in ("plan", "schema", "config", "aliases") or "--dry-run" in args or args[:2] in (
            ("automation", "plan"), ("automation", "validate"), ("automation", "init")
        ):
            require(backend_log_sizes() == before, f"Unexpected backend call during {args}")
        return result

    def stdout(*args):
        return decode_json(cli(*args).stdout, f"{args} stdout")

    validators = {}
    for name in stdout("schema")["schemas"]:
        envelope = stdout("schema", name)
        require(envelope["name"] == name, f"Wrong schema for {name}")
        schema = envelope["schema"]
        validators[name] = schema_validator(schema, name)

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
            error = validate("error-response", decode_json(result.stderr, f"{args} stderr"))["error"]
            require(error["exitCode"] == result.returncode != 0, f"Exit mismatch for {args}")
        if name == "error-response":
            require(result.stderr and not result.stdout, f"Expected only stderr for {args}")
            return error
        payload = validate(name, decode_json(result.stdout, f"{args} stdout"))
        if name == "plan-response":
            child = "automation-result" if payload["command"] == "automation" else "action-result"
            validate(child, payload["plan"])
        return payload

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
        "defaults": {"backend": "airplay", "rooms": ["Office"], "shuffle": False, "playlistId": "0012"},
        "aliases": {
            "desk": {}, "pinned": {"playlist": "Other", "playlistId": "0042"},
            "direct": {"shortcut": "Demo", "volume": 30}, "invalid": {"playlistId": " "},
        },
        "native": {"playlists": {"Office": {"Focus": "Demo"}}},
    }), encoding="utf-8")
    aliases = {row["name"]: row for row in check("aliases", "aliases")}
    require(aliases["invalid"]["invalidPlaylistId"], "Missing invalid alias marker")
    alias = aliases["desk"]
    require(alias["rooms"] == ["Office"] and alias["target"] == "", "Wrong inherited alias")
    for key, expected in (("volume", None), ("rooms", ["Office"]), ("backend", "airplay"), ("shuffle", False)):
        value = check("config-value", "config", "get", "defaults." + key)["value"]
        require(value == expected and type(value) is type(expected), f"Wrong config value for {key}")

    action = check("action-result", "play", "Focus", "--volume", "0", "--shuffle=false", "--dry-run")
    require(action["volume"] == 0 and action["shuffle"] is False, "Missing explicit settings")
    wrapped = check("plan-response", "plan", "play", "Focus")
    # Negative controls ensure that schema drift cannot silently weaken these constraints.
    require(not validators["action-result"].is_valid(dict(action, volume=101)),
            "Accepted volume over 100")
    require(not validators["action-result"].is_valid(dict(action, confirmation="maybe")),
            "Accepted an unknown confirmation")
    require(not validators["plan-response"].is_valid(dict(wrapped, ok=False)), "Accepted a failed plan")
    check_action_plans(check)
    check_preview_errors(check)
    check_routine_plans(check)

    routine = check("automation-init", "automation", "init", "--preset", "focus")["content"]
    check("automation-result", "automation", "validate", "-f", "-", stdin=routine)
    check("plan-response", "plan", "automation", "run", "-f", "-", stdin=routine)

    failure = json.dumps({
        "version": "1", "name": "fixture", "defaults": {"backend": "native", "rooms": ["Office"]},
        "steps": [{"type": "play", "query": "Focus"}, {"type": "play", "query": "Focus"}],
    })
    run = check("automation-result", "automation", "run", "-f", "-", stdin=failure, code=1)
    require(not run["ok"] and run["steps"][0]["error"] and run["steps"][1]["skipped"], "Wrong failed step")
    require((home / "shortcuts.log").read_text().splitlines() == ["run Demo"], "Unexpected Shortcut calls")

    usage = check("error-response", "schema", "unknown", code=2)
    require(usage["code"] == "USAGE_ERROR", "Wrong usage error code")
    backend = check("error-response", "native-run", "--shortcut", "Second", code=4)
    require((home / "shortcuts.log").read_text().splitlines() == ["run Demo", "run Second"],
            "Expected exactly one native-run call")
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
