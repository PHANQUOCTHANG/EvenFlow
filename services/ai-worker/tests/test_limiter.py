"""Unit tests for GlobalRateLimiter and token estimation (EV-165)."""

from __future__ import annotations

import asyncio

import pytest

from app.gemini.limiter import GlobalRateLimiter, LimiterConfig, estimate_tokens


class FakeLimiterRedis:
    """In-memory Redis double verifying Lua script loading and evalsha arguments."""

    def __init__(self, responses: list[list[int]] | None = None) -> None:
        self.load_calls: int = 0
        self.loaded_scripts: list[str] = []
        self.evalsha_calls: list[tuple[str, int, tuple[object, ...]]] = []
        self._responses = list(responses or [[1, 0]])

    async def script_load(self, script: str) -> str:
        self.load_calls += 1
        self.loaded_scripts.append(script)
        return "sha-limiter-v1"

    async def evalsha(self, sha: str, numkeys: int, *args: object) -> list[int]:
        self.evalsha_calls.append((sha, numkeys, args))
        if self._responses:
            return self._responses.pop(0)
        return [1, 0]


def test_estimate_tokens_overestimates_safely() -> None:
    assert estimate_tokens("", 0) == 256
    assert estimate_tokens("a" * 300, 512) == 100 + 512 + 256
    vn = "Xin chào EventFlow"
    assert estimate_tokens(vn, 192) == len(vn) // 3 + 192 + 256


@pytest.mark.asyncio
async def test_acquire_granted_loads_script_once_and_passes_config() -> None:
    redis = FakeLimiterRedis([[1, 0], [1, 0]])
    cfg = LimiterConfig(rpm=40, tpm=500_000, max_wait_ms=10_000)
    limiter = GlobalRateLimiter(redis, cfg)

    p1, p2 = await asyncio.gather(limiter.acquire(500), limiter.acquire(800))

    assert redis.load_calls == 1
    assert "ai:rl:req" in str(redis.evalsha_calls[0][2])
    assert p1.granted is True
    assert p1.wait_ms == 0
    assert p1.reserved_tokens == 500
    assert p2.granted is True
    assert p2.reserved_tokens == 800

    sha, numkeys, args = redis.evalsha_calls[0]
    assert sha == "sha-limiter-v1"
    assert numkeys == 2
    assert args[0] == "ai:rl:req"
    assert args[1] == "ai:rl:tok"
    assert args[2] == "acquire"
    assert args[4] == 40
    assert args[5] == 500_000
    assert args[6] in (500, 800)


@pytest.mark.asyncio
async def test_acquire_denied_caps_wait_ms_at_max_wait() -> None:
    redis = FakeLimiterRedis([[0, 4500], [0, 999_999]])
    cfg = LimiterConfig(rpm=55, tpm=900_000, max_wait_ms=12_000)
    limiter = GlobalRateLimiter(redis, cfg)

    p_short = await limiter.acquire(600)
    assert p_short.granted is False
    assert p_short.wait_ms == 4500
    assert p_short.reserved_tokens == 0

    p_capped = await limiter.acquire(600)
    assert p_capped.granted is False
    assert p_capped.wait_ms == 12_000
    assert p_capped.reserved_tokens == 0


@pytest.mark.asyncio
async def test_refund_sends_positive_delta_and_skips_non_positive() -> None:
    redis = FakeLimiterRedis([[1, 0]])
    cfg = LimiterConfig(rpm=50, tpm=800_000)
    limiter = GlobalRateLimiter(redis, cfg)

    await limiter.refund(reserved=500, actual=500)
    await limiter.refund(reserved=500, actual=750)
    assert redis.evalsha_calls == []

    await limiter.refund(reserved=1000, actual=350)
    assert len(redis.evalsha_calls) == 1
    sha, numkeys, args = redis.evalsha_calls[0]
    assert sha == "sha-limiter-v1"
    assert numkeys == 2
    assert args[0] == "ai:rl:req"
    assert args[1] == "ai:rl:tok"
    assert args[2] == "refund"
    assert args[4] == 50
    assert args[5] == 800_000
    assert args[6] == 650
