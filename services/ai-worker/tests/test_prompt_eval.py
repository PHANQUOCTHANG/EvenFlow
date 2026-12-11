"""Kiem tra bo eval 200 cau va cong chan suy giam chat luong (EVF-93 / EV-170)."""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from app.eval.runner import DEFAULT_GOLD_SET, evaluate, load_gold_set, main


def test_gold_set_has_200_cases() -> None:
    cases = load_gold_set(DEFAULT_GOLD_SET)
    assert len(cases) == 200
    cats = {c["category"] for c in cases}
    assert {"faq_intent", "guardrail_input", "guardrail_output", "moderation", "prompt_contract"}.issubset(cats)


@pytest.mark.asyncio
async def test_eval_passes_baseline_gate() -> None:
    report = await evaluate()
    assert report.total == 200
    assert report.pass_rate >= 0.98, f"failures: {report.failures}"
    assert report.delta >= -0.02
    assert report.gate_passed is True


@pytest.mark.asyncio
async def test_eval_blocks_regression_when_quality_drops(tmp_path: Path) -> None:
    fake_baseline = tmp_path / "baseline.json"
    fake_baseline.write_text(json.dumps({"pass_rate": 1.0}), encoding="utf-8")

    # Voi min_pass_rate cao hon thuc te hoac regression > 0, gate phai chan lai.
    bad_report = await evaluate(baseline_path=fake_baseline, min_pass_rate=1.01, max_regression=0.0)
    assert bad_report.gate_passed is False


def test_cli_strict_passes() -> None:
    assert main(["--strict"]) == 0
