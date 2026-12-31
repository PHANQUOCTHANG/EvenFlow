"use client";

import { useEffect, useRef, useState } from "react";

import { useVisualPreferences } from "@/components/motion/visual-preferences-provider";
import { AdmitBanner } from "@/components/queue/admit-banner";
import { OrbitalCosmosStage } from "@/components/queue/cosmos/orbital-cosmos-stage";
import { QueuePosition } from "@/components/queue/queue-position";
import {
  QueueStatusPanel,
  type ConnectionState,
  type QueueState,
} from "@/components/queue/queue-status-panel";
import { Button } from "@/components/ui";
import { LayersIcon, OrbitIcon, Volume2Icon, VolumeXIcon } from "@/components/ui/icons";
import type { QueueTransport } from "@/hooks/use-queue-status";
import { playAdmittedCue, playRankMilestoneCue, playShuffleCue } from "@/lib/audio-cues";

const INITIAL_DEMO_RANK = 2480;

/** Khu vuc thu nghiem tuong tac truc tiep cho Sanh cho 3D & Hoat anh thu hang o /showcase.
 *  Toan bo so lieu chi de minh hoa tai client, khong goi API backend. */
export function OrbitalPlayground({ admissionExpiresAt }: { admissionExpiresAt?: number }) {
  const {
    effectiveVisualMode,
    reducedMotion,
    soundEnabled,
    toggleVisualMode,
    toggleSound,
  } = useVisualPreferences();

  const [state, setState] = useState<QueueState>("LOBBY");
  const [rank, setRank] = useState<number>(INITIAL_DEMO_RANK);
  const [etaSeconds, setEtaSeconds] = useState<number | null>(360);
  const [transport, setTransport] = useState<QueueTransport>("idle");
  const [connection, setConnection] = useState<ConnectionState>("live");
  const [isShuffling, setIsShuffling] = useState(false);

  const shuffleTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (shuffleTimerRef.current) clearTimeout(shuffleTimerRef.current);
    };
  }, []);

  const clearShuffleTimer = () => {
    if (shuffleTimerRef.current) {
      clearTimeout(shuffleTimerRef.current);
      shuffleTimerRef.current = null;
    }
  };

  const enterLobby = () => {
    clearShuffleTimer();
    setIsShuffling(false);
    setState("LOBBY");
    setRank(INITIAL_DEMO_RANK);
    setEtaSeconds(null);
    setTransport("idle");
    setConnection("live");
  };

  const triggerShuffleToQueued = () => {
    clearShuffleTimer();
    setState("QUEUED");
    setRank(INITIAL_DEMO_RANK);
    setEtaSeconds(360);
    setTransport("polling");
    setConnection("live");
    setIsShuffling(true);
    shuffleTimerRef.current = setTimeout(() => {
      setIsShuffling(false);
    }, 1800);
    if (soundEnabled) playShuffleCue();
  };

  const stepRankDown = (delta: number, nextTransport: QueueTransport = "polling") => {
    clearShuffleTimer();
    setIsShuffling(false);
    setState("QUEUED");
    setConnection("live");
    setTransport(nextTransport);
    const next = Math.max(12, rank - delta);
    setRank(next);
    setEtaSeconds(Math.max(15, Math.round(next * 0.14)));
    if (soundEnabled) playRankMilestoneCue();
  };

  const triggerNearTurnSse = () => {
    clearShuffleTimer();
    setIsShuffling(false);
    setState("QUEUED");
    setConnection("live");
    setTransport("sse");
    setRank(36);
    setEtaSeconds(18);
    if (soundEnabled) playRankMilestoneCue();
  };

  const triggerAdmitted = () => {
    clearShuffleTimer();
    setIsShuffling(false);
    setState("ADMITTED");
    setConnection("live");
    setTransport("idle");
    setRank(0);
    setEtaSeconds(0);
    if (soundEnabled) playAdmittedCue();
  };

  const triggerReconnecting = () => {
    clearShuffleTimer();
    setIsShuffling(false);
    setState("QUEUED");
    setConnection("reconnecting");
    setTransport("polling");
  };

  const triggerSoldOut = () => {
    clearShuffleTimer();
    setIsShuffling(false);
    setState("SOLD_OUT");
    setConnection("live");
    setTransport("idle");
  };

  return (
    <div className="flex flex-col gap-md rounded-panel border border-border bg-surface p-md shadow-card sm:p-lg">
      {/* Thanh dieu khien mo phong trang thai */}
      <div className="flex flex-wrap items-center justify-between gap-sm border-b border-border pb-md">
        <div className="flex flex-wrap gap-xs">
          <Button
            size="sm"
            variant={state === "LOBBY" ? "primary" : "secondary"}
            onClick={enterLobby}
          >
            1. Sảnh chờ (LOBBY)
          </Button>
          <Button
            size="sm"
            variant={isShuffling ? "primary" : "secondary"}
            onClick={triggerShuffleToQueued}
          >
            2. Xáo trộn T0 → QUEUED
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => stepRankDown(350)}
          >
            3. Tụt hạng (-350)
          </Button>
          <Button
            size="sm"
            variant={state === "QUEUED" && transport === "sse" && connection === "live" ? "primary" : "secondary"}
            onClick={triggerNearTurnSse}
          >
            4. Cận lượt (SSE)
          </Button>
          <Button
            size="sm"
            variant={state === "ADMITTED" ? "primary" : "secondary"}
            onClick={triggerAdmitted}
          >
            5. Mở cổng (ADMITTED)
          </Button>
          <Button
            size="sm"
            variant={connection === "reconnecting" ? "primary" : "secondary"}
            onClick={triggerReconnecting}
          >
            Mất kết nối
          </Button>
          <Button
            size="sm"
            variant={state === "SOLD_OUT" ? "primary" : "secondary"}
            onClick={triggerSoldOut}
          >
            Hết vé
          </Button>
        </div>

        <div className="flex flex-wrap items-center gap-xs">
          {!reducedMotion ? (
            <Button
              size="sm"
              variant="tertiary"
              onClick={toggleVisualMode}
              aria-pressed={effectiveVisualMode === "3d"}
              className="whitespace-nowrap"
            >
              {effectiveVisualMode === "3d" ? <OrbitIcon size={15} className="shrink-0" /> : <LayersIcon size={15} className="shrink-0" />}
              <span>{effectiveVisualMode === "3d" ? "3D Bật" : "Tiết kiệm pin"}</span>
            </Button>
          ) : null}

          <Button
            size="sm"
            variant="tertiary"
            onClick={toggleSound}
            aria-pressed={soundEnabled}
            className="whitespace-nowrap"
          >
            {soundEnabled ? <Volume2Icon size={15} className="shrink-0" /> : <VolumeXIcon size={15} className="shrink-0" />}
            <span>{soundEnabled ? "Chuông: Bật" : "Chuông: Tắt"}</span>
          </Button>
        </div>
      </div>

      {/* Khung 3D Vu tru quy dao toi gian */}
      <OrbitalCosmosStage
        state={state}
        rank={state === "QUEUED" ? rank : null}
        initialRank={INITIAL_DEMO_RANK}
        transport={transport}
        connection={connection}
        isShuffling={isShuffling}
      />

      {state === "ADMITTED" ? (
        <AdmitBanner expiresAt={admissionExpiresAt} />
      ) : null}

      {state === "SOLD_OUT" ? (
        <QueueStatusPanel state="SOLD_OUT" connectionState={connection} />
      ) : (
        <QueuePosition
          state={state}
          rank={state === "QUEUED" ? rank : null}
          etaSeconds={etaSeconds}
          initialRank={INITIAL_DEMO_RANK}
          transport={transport}
          pollAfterMs={transport === "sse" ? 3000 : 10000}
          connection={connection}
          isShuffling={isShuffling}
        />
      )}
    </div>
  );
}
