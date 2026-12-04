#!/usr/bin/env python3
"""Small status/gate helper for desktop-workflow.json.

The workflow intentionally keeps build/deploy/live-test commands in the JSON so
they can be reviewed and resumed after a failure. This helper only handles the
parts that must be deterministic: schema validation, status queries, and the
subagent review gate.

Usage:
  scripts/desktop-workflow.py list
  scripts/desktop-workflow.py validate
  scripts/desktop-workflow.py next
  scripts/desktop-workflow.py mark <step-id> <status>
  scripts/desktop-workflow.py review <step-id> PASS|CONCERNS|FAIL [note]
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
WORKFLOW = ROOT / "desktop-workflow.json"
VALID_STATUS = {"pending", "in_progress", "done", "done_with_concerns", "blocked"}
VALID_REVIEW = {"pending", "PASS", "CONCERNS", "FAIL"}


def load() -> dict:
    with WORKFLOW.open(encoding="utf-8") as handle:
        return json.load(handle)


def save(data: dict) -> None:
    WORKFLOW.write_text(
        json.dumps(data, indent=2, ensure_ascii=False) + "\n",
        encoding="utf-8",
    )


def fail(message: str) -> None:
    print(f"error: {message}", file=sys.stderr)
    raise SystemExit(2)


def find(data: dict, step_id: str) -> dict:
    for step in data.get("steps", []):
        if step.get("id") == step_id:
            return step
    fail(f"unknown step {step_id}")


def check_gate(step: dict) -> None:
    status = step.get("status")
    review = step.get("review", {}).get("status")
    step_id = step.get("id")
    if status == "done" and review != "PASS":
        fail(f"{step_id}: done requires a PASS review (currently {review})")
    if status == "done_with_concerns" and review != "CONCERNS":
        fail(f"{step_id}: done_with_concerns requires CONCERNS (currently {review})")
    if review == "FAIL" and status in {"done", "done_with_concerns"}:
        fail(f"{step_id}: a FAIL review cannot be complete")


def validate(data: dict) -> None:
    steps = data.get("steps")
    if not isinstance(steps, list) or not steps:
        fail("steps must be a non-empty list")
    ids = set()
    for step in steps:
        step_id = step.get("id")
        if not isinstance(step_id, str) or not step_id:
            fail("every step needs an id")
        if step_id in ids:
            fail(f"duplicate step id {step_id}")
        ids.add(step_id)
        status = step.get("status")
        if status not in VALID_STATUS:
            fail(f"{step_id}: invalid status {status}")
        review = step.get("review", {})
        if review.get("status") not in VALID_REVIEW:
            fail(f"{step_id}: invalid review status {review.get('status')}")
        check_gate(step)
    print(f"workflow valid: {len(steps)} steps")


def list_steps(data: dict) -> None:
    print(f"{'id':32} {'status':20} {'review':10} title")
    for step in data.get("steps", []):
        review = step.get("review", {}).get("status", "?")
        print(
            f"{step['id']:32} {step['status']:20} {review:10} "
            f"{step.get('title', '')}"
        )


def next_step(data: dict) -> None:
    for step in data.get("steps", []):
        if step.get("review", {}).get("status") == "FAIL":
            print(step["id"])
            print(step.get("title", ""))
            print("status:", step["status"], "review: FAIL")
            return
        if step.get("status") in {"pending", "in_progress", "blocked"}:
            print(step["id"])
            print(step.get("title", ""))
            print("status:", step["status"])
            print("review:", step.get("review", {}).get("status", "?"))
            return
    print("all steps complete")


def main(argv: list[str]) -> None:
    data = load()
    if not argv or argv[0] in {"list", "-l"}:
        list_steps(data)
        return
    command = argv[0]
    if command == "validate":
        validate(data)
    elif command == "next":
        next_step(data)
    elif command == "mark":
        if len(argv) != 3:
            fail("usage: mark <step-id> <status>")
        step = find(data, argv[1])
        if argv[2] not in VALID_STATUS:
            fail(f"invalid status {argv[2]}")
        previous = step["status"]
        step["status"] = argv[2]
        try:
            check_gate(step)
        except SystemExit:
            step["status"] = previous
            raise
        save(data)
        print(f"{step['id']}: {step['status']}")
    elif command == "review":
        if len(argv) < 3:
            fail("usage: review <step-id> PASS|CONCERNS|FAIL [note]")
        step = find(data, argv[1])
        result = argv[2]
        if result not in VALID_REVIEW - {"pending"}:
            fail(f"invalid review result {result}")
        step.setdefault("review", {})["status"] = result
        if len(argv) > 3:
            step["review"]["notes"] = " ".join(argv[3:])
        elif result == "PASS":
            step["review"].pop("notes", None)
        if result == "FAIL" and step.get("status") in {"done", "done_with_concerns"}:
            step["status"] = "blocked"
        save(data)
        print(f"{step['id']}: review {result}")
    else:
        fail(f"unknown command {command}")


if __name__ == "__main__":
    main(sys.argv[1:])
