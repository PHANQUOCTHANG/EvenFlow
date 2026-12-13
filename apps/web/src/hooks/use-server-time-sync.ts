"use client";

import { useCallback, useEffect, useState } from "react";

import { serverNow, serverOffsetMs } from "@/lib/server-time";

export interface ServerTimeSyncState {
  offsetMs: number;
  synced: boolean;
  isLoading: boolean;
  error: Error | null;
  /** Lay thoi gian server hien tai da bu tru do lech. */
  getServerNow: () => number;
}

const DEFAULT_STATE: ServerTimeSyncState = {
  offsetMs: 0,
  synced: false,
  isLoading: true,
  error: null,
  getServerNow: () => Date.now(),
};

/** Nhip kiem tra dong ho may khach co bi chinh khong, va nguong coi la mot buoc nhay (lon hon do tre
 *  binh thuong cua setInterval o tab nen/may ban). */
const CLOCK_JUMP_CHECK_MS = 1_000;
const CLOCK_JUMP_THRESHOLD_MS = 2_000;

/** Hook dong bo do lech dong ho giua client va server (EVF-111, BR-O2).
 *
 * Goi endpoint `/api/time` mot lan khi mount tren browser de do round-trip time (RTT)
 * va tinh `offsetMs = (server_time + rtt/2) - clientNowMs`.
 * Neu that bai, fallback an toan ve gio client (offsetMs = 0) va ghi nhan error. */
export function useServerTimeSync(endpoint: string = "/api/time"): ServerTimeSyncState {
  const [state, setState] = useState<ServerTimeSyncState>(DEFAULT_STATE);
  // Tang len moi khi phat hien dong ho may khach nhay -> chay lai lan dong bo.
  const [resync, setResync] = useState(0);

  useEffect(() => {
    let cancelled = false;

    async function syncTime() {
      const clientReqStart = Date.now();

      try {
        const res = await fetch(endpoint, {
          method: "GET",
          headers: { Accept: "application/json" },
        });

        if (!res.ok) {
          throw new Error(`HTTP ${res.status}: Khong the lay gio server tu ${endpoint}`);
        }

        const data = await res.json();
        const clientReqEnd = Date.now();
        const rtt = Math.max(0, clientReqEnd - clientReqStart);

        // Uoc luong gio server tai thoi diem client nhan goi tin
        const estimatedServerTime = data.server_time + Math.floor(rtt / 2);
        const offset = serverOffsetMs(estimatedServerTime, clientReqEnd);

        if (!cancelled) {
          setState({
            offsetMs: offset,
            synced: true,
            isLoading: false,
            error: null,
            getServerNow: () => serverNow(offset),
          });
        }
      } catch (err) {
        if (!cancelled) {
          const errorObj = err instanceof Error ? err : new Error(String(err));
          // Dong bo LAI that bai: giu offset cu (van dung hon gio may vua bi chinh), chi ghi loi.
          setState((prev) =>
            prev.synced
              ? { ...prev, error: errorObj }
              : {
                  offsetMs: 0,
                  synced: false,
                  isLoading: false,
                  error: errorObj,
                  getServerNow: () => Date.now(),
                },
          );
        }
      }
    }

    void syncTime();

    return () => {
      cancelled = true;
    };
  }, [endpoint, resync]);

  // Dong ho may khach bi chinh (nhay) SAU khi da dong bo: offset do mot lan luc mount se sai dung bang
  // buoc nhay, va moi dong ho dem nguoc (giu ve 10:00, suat mua 15:00) dai/ngan theo — chinh lui 5 phut
  // la dong ho giu ve hien them 5 phut (DEF-BF-01). performance.now() khong theo gio he thong: phan
  // chenh giua hai dong ho qua mot nhip la buoc nhay -> dong bo lai voi server.
  useEffect(() => {
    if (typeof performance === "undefined" || typeof performance.now !== "function") return;
    let lastWall = Date.now();
    let lastMono = performance.now();
    const id = setInterval(() => {
      const wall = Date.now();
      const mono = performance.now();
      const jump = wall - lastWall - (mono - lastMono);
      lastWall = wall;
      lastMono = mono;
      if (Math.abs(jump) < CLOCK_JUMP_THRESHOLD_MS) return;
      // Hoi lai server thay vi tu tru buoc nhay: performance.now() co the dung khi may ngu (tuy he dieu
      // hanh), khi do "buoc nhay" la thoi gian ngu that va server moi la nguon dung.
      setResync((n) => n + 1);
    }, CLOCK_JUMP_CHECK_MS);
    return () => clearInterval(id);
  }, []);

  const getServerNow = useCallback(() => {
    return serverNow(state.offsetMs);
  }, [state.offsetMs]);

  return {
    ...state,
    getServerNow,
  };
}
