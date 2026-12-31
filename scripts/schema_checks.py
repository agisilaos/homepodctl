"""Shared JSON checks for the optional schema suites."""

import json

from jsonschema import Draft202012Validator


def schema_validator(schema, name):
    if schema.get("$schema") != Draft202012Validator.META_SCHEMA["$id"]:
        raise ValueError(f"{name}: expected JSON Schema draft 2020-12")
    Draft202012Validator.check_schema(schema)
    return Draft202012Validator(schema)


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"duplicate JSON key {key!r}")
        result[key] = value
    return result


def invalid_constant(token):
    raise ValueError(f"invalid JSON number {token}")


def decode_json(text, source):
    """Keep ambiguous input from being silently normalized before validation."""
    try:
        return json.loads(text, object_pairs_hook=unique_object, parse_constant=invalid_constant)
    except ValueError as exc:
        raise ValueError(f"{source}: {exc}") from exc
