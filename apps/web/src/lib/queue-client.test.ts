/**
 * Unit test cho queue-client.
 *
 * Hanh vi quan trong nhat (docs/02, Tang 2): join bi hoan ngau nhien trong
 * [0, 5000) ms. Nhip poll duoc test o lib/queue-status.test.ts va
 * hooks/use-queue-status.test.tsx.
 *
 * fetch duoc mock hoan toan; dung fake timer de khong phai cho that.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  QueueError,
  jitterDelay,
  joinQueue,
  joinWaitlist,
  queueErrorFrom,
} from "./queue-client";

const EVENT = "evt-1";

function jsonResponse(
  body: unknown,
  init: { status?: number; headers?: Record<string, string> } = {},
): Response {
  return new Response(JSON.stringify(body), {
    status: init.status ?? 200,
    headers: { "Content-Type": "application/json", ...init.headers },
  });
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("jitterDelay", () => {
  it("luon nam trong [0, max)", () => {
    for (let i = 0; i < 1000; i++) {
      const d = jitterDelay(5000);
      expect(d).toBeGreaterThanOrEqual(0);
      expect(d).toBeLessThan(5000);
      expect(Number.isInteger(d)).toBe(true);
    }
  });

  it("phan bo trai deu, khong don cuc o giay dau (issue 1412)", () => {
    const buckets = [0, 0, 0, 0, 0];
    for (let i = 0; i < 5000; i++) buckets[Math.floor(jitterDelay(5000) / 1000)]++;
    // Moi giay ~1000 mau; lech qua 30% la dau hieu random bi lech.
    for (const n of buckets) {
      expect(n).toBeGreaterThan(700);
      expect(n).toBeLessThan(1300);
    }
  });
});

describe("joinQueue", () => {
  it("goi dung endpoint va tra ve JoinResponse", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({
        state: "QUEUED",
        queue_token: "tok",
        rank: 5,
        is_new: true,
        poll_after_ms: 3000,
      }),
    );

    const res = await joinQueue(EVENT, { fp: "abc" }, { jitter: false });

    expect(res.queue_token).toBe("tok");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0];
    expect(String(url)).toContain(`/v1/events/${EVENT}/queue/join`);
    expect(init?.method).toBe("POST");
    expect(JSON.parse(String(init?.body))).toEqual({ signals: { fp: "abc" } });
  });

  it("mac dinh co jitter: chua goi fetch truoc khi het thoi gian hoan", async () => {
    vi.spyOn(Math, "random").mockReturnValue(0.5); // -> 2500ms
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ state: "QUEUED", queue_token: "t", rank: 1, is_new: true, poll_after_ms: 1 }),
    );

    const p = joinQueue(EVENT, {});
    await vi.advanceTimersByTimeAsync(2499);
    expect(fetchMock).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await p;
  });

  it("nem QueueError kem status va detail khi server tu choi", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ detail: "chua xac thuc OTP" }, { status: 403 }),
    );

    await expect(joinQueue(EVENT, {}, { jitter: false })).rejects.toMatchObject({
      name: "QueueError",
      status: 403,
      message: "chua xac thuc OTP",
    });
  });

  it("QueueError la instance cua Error", () => {
    const e = new QueueError(429, "qua nhieu");
    expect(e).toBeInstanceOf(Error);
    expect(e.status).toBe(429);
  });

  it("EV-176: gui turnstile_token khi co va bo qua khi rong", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({ state: "QUEUED", queue_token: "t1", rank: 1, is_new: true, poll_after_ms: 3000 }),
      )
      .mockResolvedValueOnce(
        jsonResponse({ state: "QUEUED", queue_token: "t2", rank: 2, is_new: true, poll_after_ms: 3000 }),
      );

    await joinQueue(EVENT, { mouse_moves: 1 }, { jitter: false, turnstileToken: "  ts-tok  " });
    await joinQueue(EVENT, { mouse_moves: 1 }, { jitter: false, turnstileToken: "   " });

    expect(JSON.parse(String(fetchMock.mock.calls[0][1]?.body))).toEqual({
      signals: { mouse_moves: 1 },
      turnstile_token: "ts-tok",
    });
    expect(JSON.parse(String(fetchMock.mock.calls[1][1]?.body))).toEqual({
      signals: { mouse_moves: 1 },
    });
  });

  it("EV-176: anh xa 403 bot-challenge va bot-blocked, giu 403 chung la FORBIDDEN", async () => {
    const challengeErr = await queueErrorFrom(
      jsonResponse({ type: "/problems/bot-challenge", detail: "can xac minh" }, { status: 403 }),
    );
    expect(challengeErr.status).toBe(403);
    expect(challengeErr.code).toBe("BOT_CHALLENGE");

    const blockedErr = await queueErrorFrom(
      jsonResponse({ type: "/problems/bot-blocked", detail: "bi chan" }, { status: 403 }),
    );
    expect(blockedErr.status).toBe(403);
    expect(blockedErr.code).toBe("BOT_BLOCKED");

    const genericErr = await queueErrorFrom(
      jsonResponse({ type: "/problems/forbidden", detail: "khong cho phep" }, { status: 403 }),
    );
    expect(genericErr.status).toBe(403);
    expect(genericErr.code).toBe("FORBIDDEN");
  });
});

describe("joinWaitlist (EVF-59)", () => {
  it("goi POST /queue/waitlist kem Idempotency-Key va tra ve WaitlistResponse", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse(
        {
          event_id: EVENT,
          status: "WAITLISTED",
          already_joined: false,
          joined_at: "2026-12-21T09:00:00Z",
        },
        { status: 201 },
      ),
    );

    const res = await joinWaitlist(EVENT, { idempotencyKey: "idem-wl-1" });

    expect(res).toEqual({
      event_id: EVENT,
      status: "WAITLISTED",
      already_joined: false,
      joined_at: "2026-12-21T09:00:00Z",
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0];
    expect(String(url)).toContain(`/v1/events/${EVENT}/queue/waitlist`);
    expect(init?.method).toBe("POST");
    expect(new Headers(init?.headers).get("Idempotency-Key")).toBe("idem-wl-1");
  });

  it("anh xa loi 409 not-sold-out va 503 waitlist-unavailable", async () => {
    const err409 = await queueErrorFrom(
      jsonResponse({ type: "/problems/not-sold-out", detail: "chua het ve" }, { status: 409 }),
    );
    expect(err409.status).toBe(409);
    expect(err409.code).toBe("NOT_SOLD_OUT");

    const err503 = await queueErrorFrom(
      jsonResponse({ type: "/problems/waitlist-unavailable", detail: "tam tat" }, { status: 503 }),
    );
    expect(err503.status).toBe(503);
    expect(err503.code).toBe("WAITLIST_UNAVAILABLE");
  });
});
