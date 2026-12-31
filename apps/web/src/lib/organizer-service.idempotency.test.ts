/**
 * Contract & regression tests: Idempotency-Key handling in lib/organizer-service.ts (EV-128, BR-O5).
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api-client";
import { IDEMPOTENCY_IN_PROGRESS, IN_PROGRESS_MAX_ATTEMPTS } from "@/lib/idempotency";
import {
  addTier,
  cancelOrganizerEvent,
  createOrganizerEvent,
  getOrganizerEventById,
  getOrganizerEvents,
  getRealtimeSales,
  submitOrganizerEvent,
  updateOrganizerEvent,
  updateTierQuota,
  type CreateEventInput,
} from "@/lib/organizer-service";
import {
  installFetch,
  json,
  problem,
  rejection,
  resetEnv,
  seedSession,
  setupEnv,
  type Call,
} from "@/test-utils/fetch-mock";

const EVT_ID = "0b6d3b52-6f6e-4f0e-9d36-2a2f1c0a9a11";
const TIER_ID = "11111111-1111-4111-8111-111111111111";
const PRINTABLE_KEY = /^[!-~]{1,255}$/;

function wire(over: Record<string, unknown> = {}) {
  return {
    id: EVT_ID,
    organizer_id: "u-1",
    slug: "rock-fest",
    title: "Rock Fest",
    description: "Mo ta",
    venue: "My Dinh",
    starts_at: "2027-12-01T12:00:00Z",
    sale_start_at: "2027-11-01T03:00:00Z",
    status: "DRAFT",
    created_at: "2026-10-01T00:00:00Z",
    updated_at: "2026-10-01T00:00:00Z",
    tiers: [{ id: TIER_ID, event_id: EVT_ID, name: "GA", price_cents: 650000, quota: 100 }],
    ...over,
  };
}

function tierWire(over: Record<string, unknown> = {}) {
  return {
    id: TIER_ID,
    event_id: EVT_ID,
    name: "GA",
    price_cents: 650000,
    quota: 100,
    ...over,
  };
}

const INPUT: CreateEventInput = {
  title: "Rock Fest",
  description: "Mo ta",
  venue: "My Dinh",
  startsAt: "2027-12-01T12:00:00Z",
  saleStartAt: "2027-11-01T03:00:00Z",
  tiers: [
    { id: "t-new-1", name: "GA", price: 650000, quota: 100 },
    { id: "t-new-2", name: "VIP", price: 1800000, quota: 10 },
  ],
};

function createRoutes(c: Call) {
  if (c.method === "POST" && c.path === "/api/v1/events") return json(wire({ tiers: [] }), 201);
  if (c.method === "POST" && c.path === `/api/v1/events/${EVT_ID}/tiers`) {
    const b = c.body as { name: string; price_cents: number; quota: number };
    return json({ id: `srv-${b.name}`, event_id: EVT_ID, ...b }, 201);
  }
  if (c.method === "POST" && c.path === `/api/v1/events/${EVT_ID}/submit`) {
    return json(wire({ status: "PENDING_REVIEW" }));
  }
  return problem(404, "/problems/not-found");
}

function inProgressResponse(retryAfter = "1") {
  return json(
    { type: IDEMPOTENCY_IN_PROGRESS, title: "Conflict", status: 409, detail: "in progress" },
    409,
    { "Content-Type": "application/problem+json", "Retry-After": retryAfter },
  );
}

const keyOf = (c: Call) => c.headers.get("Idempotency-Key");

beforeEach(() => {
  setupEnv();
  seedSession("acc-org", "ref-org", "organizer");
});

afterEach(() => {
  vi.useRealTimers();
  resetEnv();
});

describe("organizer-service Idempotency-Key (EV-128)", () => {
  it("attaches distinct printable-ASCII Idempotency-Key on createOrganizerEvent writes", async () => {
    const { calls } = installFetch(createRoutes);
    await createOrganizerEvent({ ...INPUT, submitForReview: true });

    expect(calls.map((c) => `${c.method} ${c.path}`)).toEqual([
      "POST /api/v1/events",
      `POST /api/v1/events/${EVT_ID}/tiers`,
      `POST /api/v1/events/${EVT_ID}/tiers`,
      `POST /api/v1/events/${EVT_ID}/submit`,
    ]);

    const keys = calls.map(keyOf);
    for (const k of keys) {
      expect(k).toMatch(PRINTABLE_KEY);
    }
    expect(new Set(keys).size).toBe(calls.length);
  });

  it("attaches Idempotency-Key on all POST/PUT helpers and never on GET requests", async () => {
    const { calls } = installFetch((c) => {
      if (c.method === "GET" && c.path === "/api/v1/events") return json([wire()]);
      if (c.method === "GET" && c.path === `/api/v1/events/${EVT_ID}`) return json(wire());
      if (c.method === "GET" && c.path === `/v1/organizer/events/${EVT_ID}/sales`) {
        return json({
          event_id: EVT_ID,
          generated_at: "2026-11-01T10:00:00Z",
          currency: "VND",
          totals: { gross_revenue_cents: 0, tickets_sold: 0, quota: 100, paid_orders: 0, active_holds: 0 },
          tiers: [],
          payment_breakdown: [],
        });
      }
      if (c.method === "PUT" && c.path === `/api/v1/events/${EVT_ID}`) return json(wire({ title: "Updated" }));
      if (c.method === "POST" && c.path === `/api/v1/events/${EVT_ID}/tiers`) return json(tierWire({ name: "VIP" }), 201);
      if (c.method === "PUT" && c.path === `/api/v1/events/${EVT_ID}/tiers/${TIER_ID}`) return json(tierWire({ quota: 200 }));
      if (c.method === "POST" && c.path === `/api/v1/events/${EVT_ID}/submit`) return json(wire({ status: "PENDING_REVIEW" }));
      if (c.method === "POST" && c.path === `/api/v1/events/${EVT_ID}/cancel`) return json(wire({ status: "CANCELLED" }));
      return problem(404, "/problems/not-found");
    });

    await getOrganizerEvents();
    await getOrganizerEventById(EVT_ID);
    await getRealtimeSales(EVT_ID);
    await updateOrganizerEvent(EVT_ID, { title: "Updated" });
    await addTier(EVT_ID, { id: "tmp", name: "VIP", price: 1000000, quota: 50 });
    await updateTierQuota(EVT_ID, TIER_ID, 200);
    await submitOrganizerEvent(EVT_ID);
    await cancelOrganizerEvent(EVT_ID);

    const gets = calls.filter((c) => c.method === "GET");
    const writes = calls.filter((c) => c.method === "POST" || c.method === "PUT");
    expect(gets.length).toBeGreaterThanOrEqual(5);
    expect(writes).toHaveLength(5);

    for (const c of gets) {
      expect(keyOf(c)).toBeNull();
    }
    for (const c of writes) {
      expect(keyOf(c)).toMatch(PRINTABLE_KEY);
    }
  });

  it("reuses key across NETWORK_ERROR and 503 retries, then rotates after 2xx", async () => {
    let n = 0;
    const { calls } = installFetch(() => {
      n += 1;
      if (n === 1) throw new TypeError("Failed to fetch");
      if (n === 2) return problem(503, "/problems/unavailable");
      return json(wire({ status: "PENDING_REVIEW" }));
    });

    const err1 = (await rejection(submitOrganizerEvent(EVT_ID))) as ApiError;
    expect(err1.code).toBe("NETWORK_ERROR");

    const err2 = (await rejection(submitOrganizerEvent(EVT_ID))) as ApiError;
    expect(err2.status).toBe(503);

    await submitOrganizerEvent(EVT_ID);
    await submitOrganizerEvent(EVT_ID);

    const keys = calls.map(keyOf);
    expect(keys[0]).toMatch(PRINTABLE_KEY);
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).toBe(keys[0]);
    expect(keys[3]).not.toBe(keys[0]);
  });

  it("scopes pending key by payload and user id", async () => {
    let n = 0;
    const { calls } = installFetch(() => {
      n += 1;
      if (n <= 4) return problem(503, "/problems/unavailable");
      return json(tierWire(), 201);
    });

    const tierA = { id: "t1", name: "VIP", price: 500000, quota: 100 };
    const tierB = { id: "t1", name: "VIP", price: 500000, quota: 200 };

    await rejection(addTier(EVT_ID, tierA));
    await rejection(addTier(EVT_ID, tierB));

    // Switch authenticated user -> must not reuse u-1's pending key.
    localStorage.setItem("ef_user", JSON.stringify({ id: "u-2", role: "organizer" }));
    await rejection(addTier(EVT_ID, tierA));

    // Switch back to u-1 and retry tierA -> reuses original pending key.
    localStorage.setItem("ef_user", JSON.stringify({ id: "u-1", role: "organizer" }));
    await rejection(addTier(EVT_ID, tierA));

    const keys = calls.map(keyOf);
    expect(keys[1]).not.toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[0]);
    expect(keys[3]).toBe(keys[0]);

    // Update payload scoping check.
    const upd = installFetch((c) => {
      if (c.method === "GET") return json(wire());
      return problem(503, "/problems/unavailable");
    });
    await rejection(updateOrganizerEvent(EVT_ID, { title: "Title A" }));
    await rejection(updateOrganizerEvent(EVT_ID, { title: "Title B" }));
    await rejection(updateOrganizerEvent(EVT_ID, { title: "Title A" }));
    const putKeys = upd.calls.filter((c) => c.method === "PUT").map(keyOf);
    expect(putKeys[1]).not.toBe(putKeys[0]);
    expect(putKeys[2]).toBe(putKeys[0]);
  });

  it("rotates key after definitive 422 error", async () => {
    let n = 0;
    const { calls } = installFetch(() => {
      n += 1;
      if (n === 1) return problem(422, "about:blank", "invalid state");
      return json(wire({ status: "PENDING_REVIEW" }));
    });

    await rejection(submitOrganizerEvent(EVT_ID));
    await submitOrganizerEvent(EVT_ID);

    expect(calls[0].headers.get("Idempotency-Key")).toMatch(PRINTABLE_KEY);
    expect(calls[1].headers.get("Idempotency-Key")).not.toBe(calls[0].headers.get("Idempotency-Key"));
  });

  it("forgets key on AUTH_REQUIRED thrown during request", async () => {
    // Seed an expired refresh state: apiFetch throws AUTH_REQUIRED when refresh returns 401.
    let n = 0;
    const { calls } = installFetch((c) => {
      if (c.path === "/api/v1/auth/refresh") return problem(401, "/problems/invalid-token");
      n += 1;
      if (n === 1) return problem(401, "/problems/token-expired");
      return json(wire({ status: "PENDING_REVIEW" }));
    });

    const err = (await rejection(submitOrganizerEvent(EVT_ID))) as ApiError;
    expect(err.code).toBe("AUTH_REQUIRED");
    const firstKey = calls.find((c) => c.path.endsWith("/submit"))?.headers.get("Idempotency-Key");
    expect(firstKey).toMatch(PRINTABLE_KEY);

    seedSession("acc-org-2", "ref-org-2", "organizer");
    await submitOrganizerEvent(EVT_ID);
    const submitKeys = calls.filter((c) => c.path.endsWith("/submit")).map(keyOf);
    expect(submitKeys[1]).not.toBe(submitKeys[0]);
  });

  it("waits Retry-After and resends same key on 409 idempotency-in-progress", async () => {
    vi.useFakeTimers();
    let n = 0;
    const { calls } = installFetch(() => (++n === 1 ? inProgressResponse("1") : json(wire({ status: "PENDING_REVIEW" }))));

    const p = submitOrganizerEvent(EVT_ID);
    await vi.advanceTimersByTimeAsync(500);
    expect(calls).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(600);

    const res = await p;
    expect(res.state).toBe("PENDING_REVIEW");
    expect(calls).toHaveLength(2);
    expect(keyOf(calls[0])).toBe(keyOf(calls[1]));
  });

  it("stops after IN_PROGRESS_MAX_ATTEMPTS on persistent 409 and keeps key for manual retry", async () => {
    vi.useFakeTimers();
    const { calls } = installFetch(() => inProgressResponse("1"));

    const p = rejection(submitOrganizerEvent(EVT_ID));
    await vi.advanceTimersByTimeAsync(10_000);

    const err = (await p) as ApiError;
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(409);
    expect(calls).toHaveLength(IN_PROGRESS_MAX_ATTEMPTS);
    expect(new Set(calls.map(keyOf)).size).toBe(1);

    // Manual retry reuses the same pending key.
    const next = installFetch(() => json(wire({ status: "PENDING_REVIEW" })));
    await submitOrganizerEvent(EVT_ID);
    expect(keyOf(next.calls[0])).toBe(keyOf(calls[0]));
  });

  it("forgets key when 409 idempotency-in-progress is followed by definitive 422 (G-6)", async () => {
    vi.useFakeTimers();
    let n = 0;
    const { calls } = installFetch(() => {
      n += 1;
      if (n === 1) return inProgressResponse("1");
      if (n === 2) return problem(422, "about:blank", "cannot submit");
      return json(wire({ status: "PENDING_REVIEW" }));
    });

    const p = rejection(submitOrganizerEvent(EVT_ID));
    await vi.advanceTimersByTimeAsync(2_000);
    expect(((await p) as ApiError).status).toBe(422);

    await submitOrganizerEvent(EVT_ID);
    expect(calls).toHaveLength(3);
    expect(keyOf(calls[2])).not.toBe(keyOf(calls[0]));
  });
});
