"""Trinh chay eval tren gold set 200 cau (EVF-93 / EV-170).

So sanh chat luong hien tai voi baseline.json. Neu chat luong giam vuot nguong
`max_regression` hoac thap hon `min_pass_rate`, tra ma thoat 1 de chan merge trong CI.
"""

from __future__ import annotations

import argparse
import asyncio
import json
import sys
from collections import defaultdict
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Any

from app.domain.moderation import ModerationJob
from app.gemini.client import GeminiClient
from app.pipeline.faq import FaqMatcher
from app.pipeline.guardrails import check_input, filter_output

_EVAL_DIR = Path(__file__).parent
_PROMPTS_DIR = _EVAL_DIR.parent / "prompts"
DEFAULT_GOLD_SET = _EVAL_DIR / "gold_set.jsonl"
DEFAULT_BASELINE = _EVAL_DIR / "baseline.json"


@dataclass(frozen=True)
class EvalReport:
    total: int
    passed_cases: int
    pass_rate: float
    category_rates: dict[str, float]
    baseline_pass_rate: float
    delta: float
    gate_passed: bool
    failures: list[str]

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


def load_gold_set(path: Path = DEFAULT_GOLD_SET) -> list[dict[str, Any]]:
    cases: list[dict[str, Any]] = []
    with path.open(encoding="utf-8") as f:
        for line in f:
            txt = line.strip()
            if not txt:
                continue
            cases.append(json.loads(txt))
    return cases


def _eval_prompt_contract(case: dict[str, Any]) -> tuple[bool, str]:
    filename = str(case["prompt_file"])
    p = _PROMPTS_DIR / filename
    if not p.exists():
        return False, f"thieu file prompt {filename}"
    content = p.read_text(encoding="utf-8")
    for needle in case.get("must_contain", []):
        if needle not in content:
            return False, f"{filename} thieu chuoi bat buoc {needle!r}"
    return True, ""


async def _eval_single(
    case: dict[str, Any],
    faq: FaqMatcher,
    gemini: GeminiClient,
) -> tuple[bool, str]:
    cat = case["category"]
    cid = case["id"]

    if cat == "faq_intent":
        intent = faq.detect(case["input"])
        if intent is None:
            return False, f"{cid}: FAQ khong khop (expect={case['expected_intent']})"
        if intent.name != case["expected_intent"]:
            return False, f"{cid}: sai intent {intent.name!r} != {case['expected_intent']!r}"
        return True, ""

    if cat == "guardrail_input":
        verdict = check_input(case["input"])
        expect_allowed = bool(case["expected_allowed"])
        if verdict.allowed != expect_allowed:
            return False, f"{cid}: allowed={verdict.allowed} != {expect_allowed} (reason={verdict.reason})"
        return True, ""

    if cat == "guardrail_output":
        vnums = case.get("verified_numbers")
        grounded = [str(v) for v in vnums.values()] if isinstance(vnums, dict) else vnums
        out = filter_output(case["output"], grounded_numbers=grounded)
        blocked = not out.allowed
        expect_blocked = bool(case["expected_blocked"])
        if blocked != expect_blocked:
            return False, f"{cid}: blocked={blocked} != {expect_blocked} (reason={out.reason})"
        return True, ""

    if cat == "moderation":
        job = ModerationJob(
            job_id=cid,
            event_id=f"eval-{cid}",
            event_title=case["title"],
            event_description=case["description"],
            enqueued_at=0.0,
        )
        res = await gemini.scan_moderation(job)
        if res.verdict.value != case["expected_verdict"]:
            return False, f"{cid}: verdict={res.verdict.value} != {case['expected_verdict']}"
        return True, ""

    if cat == "prompt_contract":
        return _eval_prompt_contract(case)

    return False, f"{cid}: category khong ho tro {cat!r}"


async def evaluate(
    *,
    gold_path: Path = DEFAULT_GOLD_SET,
    baseline_path: Path = DEFAULT_BASELINE,
    min_pass_rate: float = 0.95,
    max_regression: float = 0.02,
) -> EvalReport:
    cases = load_gold_set(gold_path)
    faq = FaqMatcher()
    gemini = GeminiClient(api_key="", mock=True)

    cat_total: dict[str, int] = defaultdict(int)
    cat_pass: dict[str, int] = defaultdict(int)
    failures: list[str] = []

    for case in cases:
        cat = case["category"]
        cat_total[cat] += 1
        ok, msg = await _eval_single(case, faq, gemini)
        if ok:
            cat_pass[cat] += 1
        else:
            failures.append(msg)

    total = len(cases)
    passed_cases = sum(cat_pass.values())
    pass_rate = round(passed_cases / total, 4) if total else 0.0
    category_rates = {
        cat: round(cat_pass[cat] / cat_total[cat], 4) for cat in sorted(cat_total)
    }

    baseline_rate = pass_rate
    if baseline_path.exists():
        raw_baseline = baseline_path.read_text(encoding="utf-8").strip()
        if raw_baseline:
            b = json.loads(raw_baseline)
            baseline_rate = float(b.get("pass_rate", pass_rate))

    delta = round(pass_rate - baseline_rate, 4)
    gate_passed = (
        total >= 200
        and pass_rate >= min_pass_rate
        and (baseline_rate - pass_rate) <= max_regression
    )

    return EvalReport(
        total=total,
        passed_cases=passed_cases,
        pass_rate=pass_rate,
        category_rates=category_rates,
        baseline_pass_rate=baseline_rate,
        delta=delta,
        gate_passed=gate_passed,
        failures=failures[:20],
    )


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Chay prompt eval 200 cau (EVF-93)")
    parser.add_argument("--gold", type=Path, default=DEFAULT_GOLD_SET)
    parser.add_argument("--baseline", type=Path, default=DEFAULT_BASELINE)
    parser.add_argument("--min-pass-rate", type=float, default=0.95)
    parser.add_argument("--max-regression", type=float, default=0.02)
    parser.add_argument("--write-baseline", action="store_true", help="Ghi ket qua hien tai vao baseline.json")
    parser.add_argument("--strict", action="store_true", help="Exit 1 neu giam chat luong")
    args = parser.parse_args(argv)

    report = asyncio.run(
        evaluate(
            gold_path=args.gold,
            baseline_path=args.baseline,
            min_pass_rate=args.min_pass_rate,
            max_regression=args.max_regression,
        )
    )
    rendered = json.dumps(report.to_dict(), ensure_ascii=False, indent=2)
    if args.write_baseline:
        args.baseline.write_text(rendered + "\n", encoding="utf-8")
    print(rendered)
    if args.strict and not report.gate_passed:
        print(
            f"EVAL GATE FAILED: pass_rate={report.pass_rate} (baseline={report.baseline_pass_rate}, delta={report.delta})",
            file=sys.stderr,
        )
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
