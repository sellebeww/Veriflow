#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2026 Vassel Goleyu

"""Phase 10 oracle using only Python's standard library and the published wire format."""

import argparse
from collections import Counter, defaultdict
from copy import deepcopy
import hashlib
import json
import operator
from pathlib import Path


VECTORS = Path(__file__).resolve().parents[1] / "spec" / "vectors"


def sha(data):
    return hashlib.sha256(data).digest()


def leaf(data):
    return sha(b"\x00" + data)


def node(left, right):
    return sha(b"\x01" + left + right)


def split(size):
    return 1 << ((size - 1).bit_length() - 1)


def root(leaves):
    if not leaves:
        return sha(b"")
    if len(leaves) == 1:
        return leaf(leaves[0])
    pivot = split(len(leaves))
    return node(root(leaves[:pivot]), root(leaves[pivot:]))


def audit_path(leaves, index):
    if len(leaves) == 1:
        return []
    pivot = split(len(leaves))
    if index < pivot:
        return audit_path(leaves[:pivot], index) + [root(leaves[pivot:])]
    return audit_path(leaves[pivot:], index - pivot) + [root(leaves[:pivot])]


def proof_root(index, size, data, path):
    if not 0 <= index < size:
        raise ValueError("index outside tree")
    if size == 1:
        return leaf(data)
    pivot = split(size)
    if index < pivot:
        return node(proof_root(index, pivot, data, path), next(path))
    right = proof_root(index - pivot, size - pivot, data, path)
    return node(next(path), right)


def reject(value):
    raise ValueError(f"invalid v1 JSON value: {value!r}")


def integer(raw):
    value = int(raw)
    if abs(value) > 2**53 - 1:
        reject(raw)
    return value


def object_members(pairs):
    result = {}
    for key, value in pairs:
        if not key.isascii() or key in result:
            reject(key)
        result[key] = value
    return result


def parse(raw):
    value = json.loads(raw.decode("utf-8"), parse_int=integer, parse_float=reject,
                       parse_constant=reject, object_pairs_hook=object_members)
    pending = [value]
    while pending:
        current = pending.pop()
        if current is None:
            reject(current)
        if isinstance(current, list):
            pending.extend(current)
        if isinstance(current, dict):
            pending.extend(current.values())
    return value


def canonical(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True,
                      separators=(",", ":")).encode("utf-8")


def cryptography():
    corpus = json.loads((VECTORS / "v1.json").read_bytes())
    for row in corpus["canonical"]:
        raw = row["input"].encode() if "input" in row else bytes.fromhex(row["input_hex"])
        try:
            encoded = canonical(parse(raw))
        except (ValueError, UnicodeError):
            assert "canonical" not in row, row["name"]
        else:
            assert encoded == row["canonical"].encode(), row["name"]
            assert (encoded == raw) == row["strict"], row["name"]

    merkle = corpus["merkle"]
    for row in merkle["leaves"]:
        assert leaf(bytes.fromhex(row["data_hex"])).hex() == row["hash"], row
    for row in merkle["nodes"]:
        assert node(bytes.fromhex(row["left"]), bytes.fromhex(row["right"])).hex() == row["hash"], row
    leaves = [i.to_bytes(4, "big") for i in range(max(x["count"] for x in merkle["roots"]))]
    for row in merkle["roots"]:
        assert root(leaves[:row["count"]]).hex() == row["root"], row
    for row in merkle["proofs"]:
        path = [bytes.fromhex(x) for x in row["path"]]
        if row["valid"]:
            assert path == audit_path(leaves[:row["count"]], row["index"]), row
        pending = iter(path)
        try:
            actual = proof_root(row["index"], row["count"], bytes.fromhex(row["leaf_hex"]), pending)
            valid = actual.hex() == row["root"] and next(pending, None) is None
        except (ValueError, StopIteration):
            valid = False
        assert valid == row["valid"], row

    # RFC 6962 section 2.1. Known outputs from transparency-dev/merkle v0.0.2,
    # testonly/constants.go, independently retrieved for the audit.
    reference_data = ["", "00", "10", "2021", "3031", "40414243",
                      "5051525354555657", "606162636465666768696a6b6c6d6e6f"]
    reference_roots = {
        0: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
        3: "aeb6bcfe274b70a14fb067a5e5578264db0fa9b51af5e0ba159158f329e06e77",
        8: "5dc9da79a70659a9ad559cb701ded9a2ab9d823aad2f4960cfe370eff4604328",
    }
    reference_leaves = list(map(bytes.fromhex, reference_data))
    for size, expected in reference_roots.items():
        assert root(reference_leaves[:size]).hex() == expected, size

    protocol = corpus["protocol"]
    for row in protocol["records"]:
        raw = row["canonical"].encode()
        assert canonical(parse(raw)) == raw, row["name"]
        hash_fn = {"merkle_leaf": leaf, "sha256": sha}.get(row.get("hash_kind"))
        if hash_fn:
            assert hash_fn(raw).hex() == row["hash"], row["name"]
    owner = protocol["owner"]
    assert sha(b"veriflow/v1/owner" + bytes.fromhex(owner["test_secret_hex"])).hex() == owner["commitment"]
    frames = [row for row in corpus["signatures"]["cases"] if row["valid"]]
    for row in frames:
        prefix = f"veriflow/v1/{row['domain']}\n".encode("ascii")
        assert bytes.fromhex(row["message_hex"]) == prefix + row["canonical_payload"].encode()
    print(f"Cryptography: {len(corpus['canonical'])} canonical cases, "
          f"{len(merkle['leaves'])} leaf hashes, {len(merkle['nodes'])} node hashes, "
          f"{len(merkle['roots'])} roots, {len(merkle['proofs'])} paths, "
          f"{len(reference_roots)} RFC reference roots, {len(protocol['records'])} protocol records, "
          f"{len(frames)} domain frames and owner")


PREDICATES = {">=": operator.ge, "<=": operator.le, "==": operator.eq, "in": lambda item, items: item in items}


def allocate(selection):
    rules = selection["rules"]
    entries = selection["entries"]
    latest = {event["ticket"]: event for event in sorted(selection["decisions"], key=lambda e: e["seq"])}
    eligible = defaultdict(list)
    outcomes = {}
    randomness = bytes.fromhex(selection["randomness"])
    for entry in entries:
        ticket, track, attrs = (entry[k] for k in ("ticket", "track", "attrs"))
        decision = latest.get(ticket)
        row = {"ticket": ticket, "track": track, "tie_used": False}
        outcomes[ticket] = row
        if decision and decision["decision"] == "disqualify":
            row.update(status="disqualified", reason=decision["reason"])
            continue
        for index, predicate in enumerate(rules["eligibility"][track]):
            if not PREDICATES[predicate["op"]](attrs[predicate["attr"]], predicate["value"]):
                row.update(status="ineligible", failed_predicate=index)
                break
        else:
            primary = tuple(attrs[key["attr"]] * (-1 if key["dir"] == "desc" else 1)
                            for key in rules["ranking"][track])
            raw_ticket = bytes.fromhex(ticket)
            eligible[track].append((primary, sha(randomness + raw_ticket), ticket))

    seats = {track["id"]: track["quota"] for track in rules["tracks"]}
    for track in rules["order"]:
        candidates = sorted(eligible[track])
        groups = Counter(primary for primary, _, _ in candidates)
        for rank, (primary, _, ticket) in enumerate(candidates, start=1):
            row = outcomes[ticket]
            row.update(rank=rank, tie_used=groups[primary] > 1)
            if rank <= seats[track]:
                row.update(status="accepted")
            else:
                row.update(status="waitlist", waitlist_position=rank - seats[track])
        if track in rules["overflow"]:
            seats[rules["overflow"][track]] += max(0, seats[track] - len(candidates))
    return [outcomes[entry["ticket"]] for entry in sorted(entries, key=lambda x: x["seq"])]


def scenario(template, name, quotas, entries, *, chain=False, threshold=None, restore=False):
    rules = deepcopy(template)
    rules["sel"] = name
    order = list("abc"[:len(quotas)])
    rules.update(
        tracks=[{"id": track, "name": track.upper(), "quota": quota} for track, quota in zip(order, quotas)],
        order=order,
        overflow=dict(zip(order, order[1:])) if chain else {},
        ranking={track: [{"attr": "score", "dir": "desc"}] for track in order},
        eligibility={
            track: [] if threshold is None else [{"attr": "score", "op": ">=", "value": threshold}]
            for track in order
        },
    )
    leaves = [
        {"v": 1, "sel": name, "ticket": f"{i + 15:032x}", "seq": i,
         "track": track, "attrs": {"score": score}, "owner": sha(bytes([i])).hex(), "at": 1722803200}
        for i, (track, score) in enumerate(entries, 1)
    ]
    events = []
    if restore:
        for i, action in enumerate(("disqualify", "reinstate"), 1):
            events.append({"v": 1, "sel": name, "seq": i, "ticket": leaves[0]["ticket"],
                           "decision": action, "reason": "dokumen", "at": 1722803280})
    return {"name": name, "rules": rules, "entries": leaves[::-1], "decisions": events[::-1],
            "randomness": sha(name.encode()).hex()}


def allocation(write):
    worked = json.loads((VECTORS / "allocation-v1.json").read_bytes())["cases"]
    for selection in worked:
        actual = allocate(selection)
        assert actual == selection["outcomes"], selection["name"]
        assert sha(canonical(actual)).hex() == selection["result_hash"], selection["name"]

    template = worked[0]["rules"]
    cases = [
        scenario(template, "audit-three-way-tie", [1], [("a", 73)] * 3),
        scenario(template, "audit-chained-overflow", [4, 0, 0], [("a", 3), ("b", 5), ("c", 7), ("c", 8), ("c", 9)], chain=True),
        scenario(template, "audit-zero-quota", [0, 2], [("a", 91), ("a", 51), ("b", 17)]),
        scenario(template, "audit-restored-ticket", [1], [("a", 98), ("a", 95)], restore=True),
        scenario(template, "audit-no-eligible", [3], [("a", 1), ("a", 2)], threshold=3),
    ]
    for selection in cases:
        result = selection["outcomes"] = allocate(selection)
        selection["result_hash"] = sha(canonical(result)).hex()
    expected = json.dumps({"version": 1, "cases": cases}, ensure_ascii=False, indent=2) + "\n"
    path = VECTORS / "audit-allocation-v1.json"
    if write:
        path.write_text(expected, encoding="utf-8")
    else:
        assert path.read_text(encoding="utf-8") == expected, path
    print(f"Allocation: {len(worked)} worked examples and {len(cases)} additional scenarios")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true", help="regenerate the independent allocation fixtures")
    arguments = parser.parse_args()
    cryptography()
    allocation(arguments.write)
