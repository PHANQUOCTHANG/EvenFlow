"""Gom cum thong ke hanh vi truoc khi dua vao LLM (EVF-90 / EV-167, BR-B2).

Nguyen tac bat buoc:
    - KHONG BAO GIO day log tho, IP day du, user_id, email, hay cookie/token vao prompt LLM.
    - Chi tong hop dac trung so luong cua tung cum (sample_count, mean_interval_ms,
      stddev_interval_ms, burst_ratio, error_rate, unique_fingerprints, anomaly_score).
"""

from __future__ import annotations

import hashlib
import math
from collections import defaultdict
from dataclasses import asdict, dataclass
from typing import Any

# Nguong phat hien cum bat thuong.
MIN_CLUSTER_SAMPLES = 5
BURST_INTERVAL_MS = 150.0
ANOMALY_SCORE_THRESHOLD = 0.55


@dataclass(frozen=True)
class ClusterSummary:
    cluster_id: str
    window_seconds: int
    ua_family: str
    sample_count: int
    unique_fingerprints: int
    mean_interval_ms: float
    stddev_interval_ms: float
    burst_ratio: float
    error_rate: float
    anomaly_score: float

    def to_llm_dict(self) -> dict[str, Any]:
        """Chi xuat truong tong hop an danh, loai bo hoan toan PII/log tho."""
        return asdict(self)


def _anon_cluster_id(ua_family: str, bucket: str) -> str:
    digest = hashlib.sha256(f"{ua_family}:{bucket}".encode()).hexdigest()[:10]
    return f"cls-{digest}"


def _safe_float(v: Any, default: float = 0.0) -> float:
    if isinstance(v, bool):
        return default
    try:
        num = float(v)
        return num if math.isfinite(num) else default
    except (TypeError, ValueError):
        return default


def summarize_clusters(
    events: list[dict[str, Any]],
    *,
    window_seconds: int = 30,
    min_samples: int = MIN_CLUSTER_SAMPLES,
    threshold: float = ANOMALY_SCORE_THRESHOLD,
) -> list[ClusterSummary]:
    """Gom cum danh sach ban ghi hanh vi va tinh diem bat thuong theo thong ke.

    Moi ban ghi tho (`ip`, `user_id`, `raw_log`, `fingerprint`...) chi duoc dung cuc bo
    de gom nhom va dem cardinality; tuyet doi khong giu lai gia tri tho trong output.
    """
    groups: dict[tuple[str, str], list[dict[str, Any]]] = defaultdict(list)
    for ev in events:
        if not isinstance(ev, dict):
            continue
        ua_family = str(ev.get("ua_family") or "unknown").strip()[:32] or "unknown"
        subnet_bucket = str(ev.get("subnet_bucket") or ev.get("ip_prefix") or "global").strip()[:32]
        groups[(ua_family, subnet_bucket)].append(ev)

    summaries: list[ClusterSummary] = []
    for (ua_family, bucket), items in sorted(groups.items()):
        n = len(items)
        if n < min_samples:
            continue

        intervals = [max(0.0, _safe_float(x.get("interval_ms"), 500.0)) for x in items]
        mean_iv = sum(intervals) / n
        var_iv = sum((x - mean_iv) ** 2 for x in intervals) / n
        std_iv = math.sqrt(var_iv)

        burst_count = sum(1 for x in intervals if x < BURST_INTERVAL_MS)
        burst_ratio = burst_count / n

        err_count = sum(
            1
            for x in items
            if bool(x.get("rate_limited")) or int(_safe_float(x.get("status_code"), 200)) >= 400
        )
        error_rate = err_count / n

        fp_set = {str(x.get("fp_hash") or x.get("fingerprint") or i) for i, x in enumerate(items)}
        unique_fps = len(fp_set)

        # Cong thuc heuristic tong hop (0..1): request deu & nhanh bat thuong + burst + error spike.
        low_iv_score = max(0.0, min(1.0, (250.0 - mean_iv) / 250.0))
        robotic_regularity = 1.0 - max(0.0, min(1.0, std_iv / max(mean_iv, 1.0)))
        score = min(
            1.0,
            round(0.45 * burst_ratio + 0.25 * low_iv_score + 0.15 * error_rate + 0.15 * robotic_regularity, 4),
        )
        if score < threshold:
            continue

        summaries.append(
            ClusterSummary(
                cluster_id=_anon_cluster_id(ua_family, bucket),
                window_seconds=max(1, int(window_seconds)),
                ua_family=ua_family,
                sample_count=n,
                unique_fingerprints=unique_fps,
                mean_interval_ms=round(mean_iv, 2),
                stddev_interval_ms=round(std_iv, 2),
                burst_ratio=round(burst_ratio, 4),
                error_rate=round(error_rate, 4),
                anomaly_score=score,
            )
        )

    summaries.sort(key=lambda c: c.anomaly_score, reverse=True)
    return summaries
