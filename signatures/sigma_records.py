"""Sigma onto parsed records: the build-time ruleset combiner for Zircolite's records mode.

The `zircolite` sub-tool runs Sigma two ways. Over RAW logs it uses Zircolite's
own rulesets (SigmaHQ converted by Zircolite-Rules-v2) and Zircolite's own
parsers. Over PARSED records — what the GoDFIR-toolz Go parsers already emit
(godaemonhunter's goauditd, gosyslog, gojournal, goshell) — it needs the same
rules fitted to those records' native field names. This converter does that:
it reads a SigmaHQ tree and writes one Zircolite ruleset per record shape
("target"), each converted by pySigma's SQLite backend through a processing
pipeline that

- maps the rule's Sigma fields onto the record's native fields (Image -> Exe,
  CommandLine -> Proctitle, ...), never the other way round: the parsers keep
  their native vocabulary (GoDFIR-toolz docs/linux §4.1);
- adds the record-type condition (RecordType, and the execve syscalls for
  auditd events), so a rule only ever reads the records it was written for;
- fails a rule that needs a field the records do not carry, rather than let
  it half-match. A rule whose only unsupported field sits in a filter is
  dropped too: the conservative side (no unfiltered false positives).

Keyword (fieldless) rules go to the syslog and journal records; Zircolite runs
them over its full-text column (`_sigma_fulltext`).

It writes ``<out-dir>/rules_<target>.json`` and ``<out-dir>/records.json``,
the manifest the sub-tool reads: per target its platform, the parser
sub-tools whose records it reads and the ruleset file. Nothing here parses a
log: the records come from the Go parsers, the rules from SigmaHQ.

Requires pySigma and pySigma-backend-sqlite (the versions Zircolite's own
rulesets are built with: pySigma 2.1.2, backend 2.3.0) and PyYAML.

    python3 sigma_records.py --sigma-dir <SigmaHQ checkout> --out-dir <dir>
"""
from __future__ import annotations

import argparse
import json
import os
import sys
from dataclasses import dataclass, field

import yaml
from sigma.backends.sqlite import sqliteBackend
from sigma.processing.conditions import ExcludeFieldCondition, LogsourceCondition
from sigma.processing.pipeline import ProcessingItem, ProcessingPipeline
from sigma.processing.transformations import (AddConditionTransformation,
                                              DetectionItemFailureTransformation,
                                              FieldMappingTransformation)
from sigma.rule import SigmaDetection, SigmaRule

# SigmaHQ's rule trees, as Zircolite's own sets convert them
RULE_TREES = ("rules", "rules-emerging-threats", "rules-threat-hunting")
FULLTEXT = "_sigma_fulltext"  # Zircolite's full-text column for keyword rules

SYSLOG_TYPES = ["syslog_line", "sshd_event", "sudo_event", "pam_session", "cron_event"]

# keyword rules name the daemon by logsource service; on a syslog line the
# daemon is the Ident, on a journal entry the Identifier (both native)
SERVICE_IDENTS = {
    "sshd": ["sshd"],
    "cron": ["CRON", "cron", "crond"],
    "sudo": ["sudo"],
    "auth": [],  # any authentication source: no daemon restriction
    "vsftpd": ["vsftpd"],
    "clamav": ["clamd", "freshclam", "clamav"],
    "guacamole": ["guacd"],
    "syslog": [],
}


@dataclass
class Target:
    name: str
    platform: str            # linux | macos: the host OS whose records it reads
    subtools: list[str]      # the parser sub-tools whose <subtool>/<asset>.jsonl it reads
    product: str             # the Sigma logsource product it converts
    category: str | None     # the logsource category (None: any)
    services: list[str] | None = None  # the logsource services (None: any)
    keyword: bool = False    # keyword rules only (True) or field rules only (False)
    mapping: dict[str, str] = field(default_factory=dict)
    condition: dict = field(default_factory=dict)
    ident_field: str = ""    # keyword targets: the record field naming the daemon
    description: str = ""


TARGETS = [
    Target("auditd_exec", "linux", ["goauditd"], "linux", "process_creation",
           mapping={"Image": "Exe", "CommandLine": "Proctitle", "ProcessId": "PID",
                    "ParentProcessId": "PPID", "CurrentDirectory": "Cwd", "User": "UIDName"},
           condition={"RecordType": "auditd_event", "SyscallName": ["execve", "execveat"]},
           description="process_creation rules over goauditd's execve events"),
    Target("linux_command", "linux", ["gosyslog", "gojournal", "goshell"], "linux", "process_creation",
           mapping={"CommandLine": "Command", "User": "Username"},
           condition={"RecordType": ["sudo_event", "cron_event", "shell_history"]},
           description="process_creation rules that read only the command line, over sudo and cron "
                       "command lines and shell history"),
    Target("linux_sudo", "linux", ["gosyslog", "gojournal"], "linux", None, services=["sudo"],
           mapping={"USER": "TargetUser", "COMMAND": "Command", "PWD": "PWD", "TTY": "TTY"},
           condition={"RecordType": "sudo_event"},
           description="sudo rules over the typed sudo command lines"),
    Target("linux_keyword_syslog", "linux", ["gosyslog"], "linux", None,
           services=[s for s in SERVICE_IDENTS] + [None], keyword=True,
           condition={"RecordType": SYSLOG_TYPES}, ident_field="Ident",
           description="keyword rules over syslog lines"),
    Target("linux_keyword_journal", "linux", ["gojournal"], "linux", None,
           services=[s for s in SERVICE_IDENTS] + [None], keyword=True,
           condition={"RecordType": SYSLOG_TYPES + ["journal_entry"]}, ident_field="Identifier",
           description="keyword rules over journal entries"),
    Target("macos_command", "macos", ["goshell"], "macos", "process_creation",
           mapping={"CommandLine": "Command", "User": "Username"},
           condition={"RecordType": "shell_history"},
           description="process_creation rules that read only the command line, over shell history"),
]


def pipeline(t: Target) -> ProcessingPipeline:
    items = []
    if not t.keyword:
        # a rule that needs a field these records do not carry fails conversion
        items.append(ProcessingItem(
            DetectionItemFailureTransformation(f"a field {t.name} records do not carry"),
            field_name_conditions=[ExcludeFieldCondition(fields=list(t.mapping))],
            identifier=f"{t.name}_unsupported"))
        items.append(ProcessingItem(FieldMappingTransformation(t.mapping), identifier=f"{t.name}_fields"))
    items.append(ProcessingItem(AddConditionTransformation(t.condition), identifier=f"{t.name}_records"))
    for service, idents in SERVICE_IDENTS.items():
        if t.keyword and idents:
            items.append(ProcessingItem(
                AddConditionTransformation({t.ident_field: idents}),
                rule_conditions=[LogsourceCondition(service=service)],
                identifier=f"{t.name}_{service}"))
    return ProcessingPipeline(name=f"godfir {t.name}", priority=50, items=items)


def has_keyword(rule: SigmaRule) -> bool:
    """A rule with a fieldless (keyword) detection item anywhere."""
    def walk(d) -> bool:
        if isinstance(d, SigmaDetection):
            return any(walk(i) for i in d.detection_items)
        return getattr(d, "field", "") is None
    return any(walk(d) for d in rule.detection.detections.values())


def load(sigma_dir: str) -> list[tuple[str, dict]]:
    docs = []
    for tree in RULE_TREES:
        for root, _, files in os.walk(os.path.join(sigma_dir, tree)):
            for name in sorted(files):
                if not name.endswith(".yml"):
                    continue
                path = os.path.join(root, name)
                with open(path, encoding="utf-8") as f:
                    d = yaml.safe_load(f)
                if (isinstance(d, dict) and isinstance(d.get("logsource"), dict)
                        and d.get("status") not in ("deprecated", "unsupported")):
                    docs.append((os.path.relpath(path, sigma_dir), d))
    return sorted(docs)


def selects(t: Target, ls: dict) -> bool:
    if ls.get("product") != t.product:
        return False
    if t.category is not None and ls.get("category") != t.category:
        return False
    if t.services is not None and ls.get("service") not in t.services:
        return False
    if t.services is None and t.category is None:
        return False
    return True


def convert(t: Target, docs: list[tuple[str, dict]]) -> tuple[list[dict], dict[str, str]]:
    backend = sqliteBackend(pipeline(t), fulltext_field=FULLTEXT)
    out, skipped = [], {}
    for path, d in docs:
        if not selects(t, d["logsource"]):
            continue
        try:
            rule = SigmaRule.from_dict(d)
        except Exception as e:  # an invalid upstream rule is not repaired
            skipped[path] = f"invalid: {e}"
            continue
        if has_keyword(rule) != t.keyword:
            continue
        try:
            converted = backend.convert_rule(rule, "zircolite")
        except Exception as e:
            skipped[path] = str(e).splitlines()[0][:200]
            continue
        if not converted:
            skipped[path] = "no query"
            continue
        merged = converted[0]
        if len(converted) > 1:  # a list condition: one SELECT per branch, ORed by Zircolite
            merged["rule"] = [q for entry in converted for q in entry["rule"]]
        out.append(merged)
    return out, skipped


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description="Convert SigmaHQ rules onto the Go parsers' records.")
    ap.add_argument("--sigma-dir", required=True, help="a SigmaHQ checkout (rules, rules-emerging-threats, ...)")
    ap.add_argument("--out-dir", required=True, help="where the rulesets and records.json land")
    ap.add_argument("--revision", default="", help="the SigmaHQ revision, recorded in records.json")
    args = ap.parse_args(argv)

    docs = load(args.sigma_dir)
    if not docs:
        print(f"sigma_records: no Sigma rules under {args.sigma_dir}", file=sys.stderr)
        return 2
    os.makedirs(args.out_dir, exist_ok=True)
    manifest = {"source": "SigmaHQ/sigma", "revision": args.revision, "targets": []}
    empty = []
    for t in TARGETS:
        rules, skipped = convert(t, docs)
        ruleset = f"rules_{t.name}.json"
        with open(os.path.join(args.out_dir, ruleset), "w", encoding="utf-8") as f:
            json.dump(rules, f, ensure_ascii=False)
        manifest["targets"].append({"name": t.name, "platform": t.platform, "subtools": t.subtools,
                                    "ruleset": ruleset, "rules": len(rules), "skipped": len(skipped),
                                    "description": t.description})
        print(f"sigma_records: {t.name:22} {len(rules):4} rules  ({len(skipped)} need fields the records lack)",
              file=sys.stderr)
        if not rules:
            empty.append(t.name)
    with open(os.path.join(args.out_dir, "records.json"), "w", encoding="utf-8") as f:
        json.dump(manifest, f, indent=1)
    if empty:  # a target that converts nothing means the pipeline or the tree is wrong
        print(f"sigma_records: no rules converted for {', '.join(empty)}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
