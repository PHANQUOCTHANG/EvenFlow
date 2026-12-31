"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";

import { ChatPanel } from "@/components/assistant/chat-panel";
import { useT } from "@/components/i18n/locale-provider";
import { useVisualPreferences } from "@/components/motion/visual-preferences-provider";
import { AdmitBanner } from "@/components/queue/admit-banner";
import { OrbitalCosmosStage } from "@/components/queue/cosmos/orbital-cosmos-stage";
import { QueuePosition } from "@/components/queue/queue-position";
import { QueueStatusPanel, type QueueState } from "@/components/queue/queue-status-panel";
import { TurnstileWidget } from "@/components/queue/turnstile-widget";
import { Badge, Button, Spinner } from "@/components/ui";
import {
  LayersIcon,
  MessageSquareIcon,
  OrbitIcon,
  Volume2Icon,
  VolumeXIcon,
} from "@/components/ui/icons";
import { useQueueStatus } from "@/hooks/use-queue-status";
import { useServerTimeSync } from "@/hooks/use-server-time-sync";
import { ApiError } from "@/lib/api-client";
import { playAdmittedCue, playShuffleCue } from "@/lib/audio-cues";
import { cn } from "@/lib/cn";
import {
  consumePendingJoinSignals,
  createSignalTracker,
  mergeSignals,
  type SignalTracker,
} from "@/lib/fingerprint";
import { joinQueue, joinWaitlist, QueueError } from "@/lib/queue-client";
import { clearQueueToken, readQueueToken, saveQueueToken } from "@/lib/queue-token";
import { consumePendingTurnstileToken } from "@/lib/turnstile";

export interface WaitingRoomProps {
  eventId: string;
  eventTitle?: string;
  autoRedirect?: boolean;
  turnstileSiteKey?: string | null;
  className?: string;
}

/** Loi join co the hanh dong duoc (AC-9, EV-176): otp/device/challenge/blocked co huong dan rieng. */
type JoinFailure = {
  kind: "otp" | "device" | "auth" | "challenge" | "blocked" | "generic";
  message?: string;
};

type WaitlistStatus =
  | { kind: "idle" }
  | { kind: "joining" }
  | { kind: "joined" }
  | { kind: "already_joined" }
  | { kind: "error"; message: string };

export function WaitingRoom({
  eventId,
  eventTitle,
  autoRedirect = true,
  turnstileSiteKey,
  className,
}: WaitingRoomProps) {
  const router = useRouter();
  const t = useT();
  const { offsetMs } = useServerTimeSync();
  const {
    effectiveVisualMode,
    reducedMotion,
    soundEnabled,
    toggleVisualMode,
    toggleSound,
  } = useVisualPreferences();

  const [token, setToken] = useState<string | null>(null);
  const [isJoining, setIsJoining] = useState(false);
  const [joinError, setJoinError] = useState<JoinFailure | null>(null);
  const [isAssistantOpen, setIsAssistantOpen] = useState(false);
  const [isShuffling, setIsShuffling] = useState(false);
  // Het ve han luc join (EV-146): khong co token de poll, nen trang thai den thang tu ket qua join.
  const [soldOut, setSoldOut] = useState(false);
  const [waitlistState, setWaitlistState] = useState<WaitlistStatus>({ kind: "idle" });
  // Moi lan tang = vao lai hang (token cu bi tu choi hoac vuot challenge Turnstile). Idempotent theo BR-Q3.
  const [joinAttempt, setJoinAttempt] = useState(0);
  const [challengeAttempt, setChallengeAttempt] = useState(0);
  const [challengeNotice, setChallengeNotice] = useState<string | null>(null);
  const redirectedRef = useRef(false);
  const rejoinedRef = useRef(false);
  const prevStateRef = useRef<QueueState | null>(null);
  const shuffleTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const trackerRef = useRef<SignalTracker | null>(null);
  const challengeTokenRef = useRef<string | null>(null);

  useEffect(() => {
    const tracker = createSignalTracker();
    tracker.start();
    trackerRef.current = tracker;
    return () => {
      tracker.stop();
      trackerRef.current = null;
    };
  }, []);

  async function handleJoinWaitlist() {
    if (waitlistState.kind === "joining") return;
    setWaitlistState({ kind: "joining" });
    try {
      const res = await joinWaitlist(eventId);
      setWaitlistState({ kind: res.already_joined ? "already_joined" : "joined" });
    } catch (err) {
      if (
        (err instanceof ApiError && err.code === "AUTH_REQUIRED") ||
        (err instanceof QueueError && err.status === 401)
      ) {
        setWaitlistState({ kind: "idle" });
        setJoinError({ kind: "auth" });
      } else if (err instanceof QueueError && err.code === "NOT_SOLD_OUT") {
        setWaitlistState({ kind: "error", message: t("waiting.waitlistNotSoldOut") });
      } else {
        setWaitlistState({ kind: "error", message: t("waiting.waitlistError") });
      }
    }
  }

  // 1. Quản lý khôi phục hoặc cấp mới queue token từ sessionStorage
  useEffect(() => {
    let cancelled = false;

    async function initQueueToken() {
      let submittedTurnstileToken: string | undefined;
      try {
        const savedToken = readQueueToken(eventId);
        if (savedToken) {
          setToken(savedToken);
          return;
        }

        // Chưa có token: gọi join (không jitter thêm vì đã jitter tại event-action-panel)
        setIsJoining(true);
        setJoinError(null);

        if (challengeTokenRef.current) {
          submittedTurnstileToken = challengeTokenRef.current;
          challengeTokenRef.current = null;
        } else {
          submittedTurnstileToken = consumePendingTurnstileToken(eventId) ?? undefined;
        }

        const liveSignals = trackerRef.current?.snapshot() ?? createSignalTracker().snapshot();
        const pendingSignals = consumePendingJoinSignals(eventId);
        const signals = pendingSignals ? mergeSignals(pendingSignals, liveSignals) : liveSignals;
        const res = await joinQueue(eventId, signals, {
          jitter: false,
          turnstileToken: submittedTurnstileToken,
        });
        if (!cancelled) {
          setChallengeNotice(null);
          if (res.state === "SOLD_OUT" || !res.queue_token) {
            setSoldOut(true);
            return;
          }
          saveQueueToken(eventId, res.queue_token);
          setToken(res.queue_token);
        }
      } catch (err) {
        if (!cancelled) {
          if (err instanceof ApiError && err.code === "AUTH_REQUIRED") {
            setJoinError({ kind: "auth" });
          } else if (err instanceof QueueError) {
            if (err.code === "OTP_REQUIRED") {
              setJoinError({ kind: "otp" });
            } else if (err.code === "DEVICE_REQUIRED") {
              setJoinError({ kind: "device" });
            } else if (err.code === "BOT_CHALLENGE") {
              if (submittedTurnstileToken) {
                setChallengeAttempt((n) => n + 1);
                setChallengeNotice(t("waiting.challengeError"));
              }
              setJoinError({ kind: "challenge", message: err.message });
            } else if (err.code === "BOT_BLOCKED") {
              setJoinError({ kind: "blocked", message: err.message });
            } else if (err.status === 401) {
              // DEF-UI-001 (EV-202): 401 khi join = chua dang nhap -> man moi dang nhap co lien ket /auth/sign-in.
              setJoinError({ kind: "auth" });
            } else if (err.status === 403) {
              setJoinError({
                kind: "generic",
                message: "Yêu cầu cần xác minh thêm trước khi vào phòng chờ.",
              });
            } else {
              setJoinError({
                kind: "generic",
                message: err.message || "Không thể kết nối vào phòng chờ. Vui lòng thử lại.",
              });
            }
          } else {
            setJoinError({
              kind: "generic",
              message: "Đã xảy ra lỗi mạng khi tham gia phòng chờ. Vui lòng thử lại.",
            });
          }
        }
      } finally {
        if (!cancelled) {
          setIsJoining(false);
        }
      }
    }

    void initQueueToken();

    return () => {
      cancelled = true;
    };
  }, [eventId, joinAttempt, t]);

  // 2. Theo dõi trạng thái xếp hàng thông qua hook tối ưu
  const { snapshot, initialRank, connection, transport, error } = useQueueStatus({
    eventId,
    token,
  });

  // 401 tu status = queue token khong con hop le (het han 24 gio, hoac cap truoc khi doi sang token ky,
  // EV-137). Vao lai hang dung MOT lan; lan hai van loi thi hien man loi de khach tu quyet dinh.
  useEffect(() => {
    if (error?.status === 401 && error.code !== "AUTH_REQUIRED" && !rejoinedRef.current) {
      rejoinedRef.current = true;
      clearQueueToken(eventId);
      setToken(null);
      setJoinAttempt((n) => n + 1);
    }
  }, [error, eventId]);

  const state: QueueState = soldOut ? "SOLD_OUT" : (snapshot?.state ?? "LOBBY");

  // 2.1 Theo doi chuyen canh LOBBY -> QUEUED (xao tron T0) & ADMITTED de kich hoat hieu ung + am thanh opt-in
  useEffect(() => {
    const prev = prevStateRef.current;
    if (prev === "LOBBY" && state === "QUEUED") {
      setIsShuffling(true);
      if (shuffleTimerRef.current) clearTimeout(shuffleTimerRef.current);
      shuffleTimerRef.current = setTimeout(() => {
        setIsShuffling(false);
      }, 1800);
      if (soundEnabled) playShuffleCue();
    } else if (prev !== "ADMITTED" && state === "ADMITTED") {
      if (soundEnabled) playAdmittedCue();
    }
    prevStateRef.current = state;
  }, [state, soundEnabled]);

  useEffect(() => {
    return () => {
      if (shuffleTimerRef.current) clearTimeout(shuffleTimerRef.current);
    };
  }, []);

  // 2.2 Dong bo tieu de tab trinh duyet de khach lam viec khac khong lo luot mua
  useEffect(() => {
    if (typeof document === "undefined") return;
    const baseName = eventTitle || "EventFlow";
    const previousTitle = document.title;

    if (state === "ADMITTED") {
      document.title = `Đến lượt bạn! | ${baseName}`;
    } else if (state === "QUEUED" && typeof snapshot?.rank === "number") {
      document.title = `(#${snapshot.rank.toLocaleString("vi-VN")}) ${baseName}`;
    } else if (state === "LOBBY") {
      document.title = `Phòng chờ | ${baseName}`;
    } else if (state === "SOLD_OUT") {
      document.title = `Hết vé | ${baseName}`;
    }

    return () => {
      document.title = previousTitle;
    };
  }, [state, snapshot?.rank, eventTitle]);

  // 3. Tự động điều hướng sang bước chọn vé khi đã tới lượt (AC-6)
  useEffect(() => {
    if (state === "ADMITTED" && autoRedirect && !redirectedRef.current) {
      redirectedRef.current = true;
      router.push(`/checkout/${eventId}`);
    }
  }, [state, autoRedirect, eventId, router]);

  // Loading ban đầu lúc gọi join
  if (isJoining) {
    return (
      <div className={cn("flex flex-col items-center justify-center p-xl gap-md", className)}>
        <Spinner size="lg" />
        <p className="text-body-lg text-fg font-medium">Đang đăng ký vào phòng chờ...</p>
      </div>
    );
  }

  // Phien dang nhap het han (join hoac poll): moi dang nhap lai thay vi bao loi mang (F-11).
  if (joinError?.kind === "auth" || error?.code === "AUTH_REQUIRED") {
    return (
      <div
        role="alert"
        className={cn(
          "flex flex-col items-center justify-center p-xl gap-md rounded-panel border border-danger bg-danger-soft text-center",
          className,
        )}
      >
        <p className="text-body-md text-fg">{t("waiting.signInRequired")}</p>
        <Link
          href="/auth/sign-in"
          className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-transparent bg-primary px-md py-sm text-label-md text-primary-fg hover:bg-primary-hover"
        >
          {t("checkout.signInAction")}
        </Link>
      </div>
    );
  }

  // Thử thách Turnstile khi backend trả 403 /problems/bot-challenge (EV-176)
  if (joinError?.kind === "challenge") {
    return (
      <div
        role="region"
        aria-label={t("waiting.challengeTitle")}
        className={cn(
          "flex flex-col items-center justify-center p-xl gap-md rounded-panel border border-border bg-surface text-center max-w-lg mx-auto",
          className
        )}
      >
        <span className="text-headline-md font-bold text-fg">{t("waiting.challengeTitle")}</span>
        <p className="text-body-md text-fg-muted">{t("waiting.challengeBody")}</p>
        {challengeNotice ? (
          <p
            role="alert"
            className="w-full rounded-card border border-danger bg-danger-soft px-md py-sm text-body-sm text-danger"
          >
            {challengeNotice}
          </p>
        ) : null}
        <TurnstileWidget
          key={challengeAttempt}
          siteKey={turnstileSiteKey}
          action="queue-challenge"
          appearance="always"
          allowMockFallback={true}
          onVerify={(tok) => {
            challengeTokenRef.current = tok;
            setChallengeNotice(null);
            setJoinError(null);
            setJoinAttempt((n) => n + 1);
          }}
        />
      </div>
    );
  }

  // Bị chặn hẳn khi backend trả 403 /problems/bot-blocked (EV-176)
  if (joinError?.kind === "blocked") {
    return (
      <div
        role="alert"
        className={cn(
          "flex flex-col items-center justify-center p-xl gap-md rounded-panel border border-danger bg-danger-soft text-center max-w-lg mx-auto",
          className
        )}
      >
        <span className="text-headline-md font-bold text-danger">{t("waiting.blockedTitle")}</span>
        <p className="text-body-md text-fg">{t("waiting.blockedBody")}</p>
        <Link
          href="/events"
          className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-transparent bg-primary px-md py-sm text-label-md text-primary-fg hover:bg-primary-hover"
        >
          {t("waiting.backToEvents")}
        </Link>
      </div>
    );
  }

  // Lỗi khi join
  if (joinError) {
    return (
      <div
        role="alert"
        className={cn(
          "flex flex-col items-center justify-center p-xl gap-md rounded-panel border border-danger bg-danger-soft text-center",
          className,
        )}
      >
        <span className="text-headline-md font-bold text-danger">
          {joinError.kind === "otp"
            ? t("waiting.otpRequiredTitle")
            : joinError.kind === "device"
              ? t("waiting.deviceRequiredTitle")
              : "Không thể vào phòng chờ"}
        </span>
        <p className="text-body-md text-fg">
          {joinError.kind === "otp"
            ? t("waiting.otpRequiredBody")
            : joinError.kind === "device"
              ? t("waiting.deviceRequiredBody")
              : joinError.message}
        </p>
        {joinError.kind !== "generic" ? (
          <Link
            href="/auth/sign-in"
            className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-transparent bg-primary px-md py-sm text-label-md text-primary-fg hover:bg-primary-hover"
          >
            {joinError.kind === "otp" ? t("waiting.otpRequiredAction") : t("waiting.deviceRequiredAction")}
          </Link>
        ) : null}
        <Button
          variant="secondary"
          onClick={() => {
            clearQueueToken(eventId);
            window.location.reload();
          }}
        >
          Thử lại
        </Button>
      </div>
    );
  }

  // Lỗi terminal từ status (401 đang được tự vào lại hàng ở trên, không nháy màn lỗi)
  if (error && !(error.status === 401 && !rejoinedRef.current) && !isJoining) {
    return (
      <div
        role="alert"
        className={cn(
          "flex flex-col items-center justify-center p-xl gap-md rounded-panel border border-danger bg-danger-soft text-center",
          className,
        )}
      >
        <span className="text-headline-md font-bold text-danger">Phiên xếp hàng không hợp lệ</span>
        <p className="text-body-md text-fg">
          {error.message || "Phiên của bạn đã hết hạn hoặc không tìm thấy. Vui lòng xếp hàng lại."}
        </p>
        <Button
          variant="secondary"
          onClick={() => {
            clearQueueToken(eventId);
            window.location.reload();
          }}
        >
          Xếp hàng lại từ đầu
        </Button>
      </div>
    );
  }

  return (
    <div
      className={cn(
        "mx-auto flex w-full max-w-3xl flex-col gap-md py-sm transition-[padding] duration-200 motion-reduce:transition-none sm:gap-lg sm:py-lg",
        isAssistantOpen ? "xl:max-w-5xl xl:pr-[436px]" : null,
        className,
      )}
    >
      {/* Tiêu đề & điều khiển trải nghiệm */}
      <header className="flex flex-col items-start justify-between gap-sm border-b border-border pb-md sm:flex-row sm:items-center sm:gap-md">
        <div>
          <span className="text-label-md text-fg-muted block">Phòng chờ trực tuyến</span>
          <h1 className="text-headline-lg text-fg">
            {eventTitle || "Sự kiện EventFlow"}
          </h1>
        </div>

        <div className="flex flex-wrap items-center gap-xs">
          {!reducedMotion ? (
            <Button
              variant="secondary"
              size="sm"
              onClick={toggleVisualMode}
              aria-pressed={effectiveVisualMode === "3d"}
              aria-label={
                effectiveVisualMode === "3d"
                  ? "Chuyển sang chế độ tiết kiệm pin 2D"
                  : "Bật không gian 3D Vũ trụ quỹ đạo"
              }
              className="flex items-center gap-xs"
            >
              {effectiveVisualMode === "3d" ? <OrbitIcon size={15} /> : <LayersIcon size={15} />}
              <span>{effectiveVisualMode === "3d" ? "3D" : "Tiết kiệm pin"}</span>
            </Button>
          ) : null}

          <Button
            variant="secondary"
            size="sm"
            onClick={toggleSound}
            aria-pressed={soundEnabled}
            aria-label={soundEnabled ? "Tắt chuông báo tới lượt" : "Bật chuông báo tới lượt"}
            className="flex items-center gap-xs"
          >
            {soundEnabled ? <Volume2Icon size={15} /> : <VolumeXIcon size={15} />}
            <span className="sr-only sm:not-sr-only">
              {soundEnabled ? "Chuông: Bật" : "Chuông: Tắt"}
            </span>
          </Button>

          <Button
            variant="secondary"
            size="sm"
            onClick={() => setIsAssistantOpen(true)}
            className="flex items-center gap-xs"
            aria-label="Mở trợ lý ảo AI"
          >
            <MessageSquareIcon size={15} />
            <span>Hỏi trợ lý AI</span>
          </Button>

          {connection === "reconnecting" && (
            <Badge variant="pending">Đang kết nối lại...</Badge>
          )}
          {connection === "offline" && <Badge variant="failed">Mất kết nối</Badge>}
          {connection === "live" && (
            <Badge variant={state === "ADMITTED" ? "admitted" : "queued"}>
              {state === "ADMITTED" ? "Tới lượt" : "Trực tiếp"}
            </Badge>
          )}
        </div>
      </header>

      {/* Sảnh chờ 3D Vũ trụ quỹ đạo tối giản (tự pause khi ẩn tab, fallback 2D khi tắt WebGL) */}
      <OrbitalCosmosStage
        state={state}
        rank={snapshot?.rank ?? null}
        initialRank={initialRank}
        transport={transport}
        connection={connection}
        isShuffling={isShuffling}
      />

      {/* Thông báo đang kết nối lại (BR-Q7: mất kết nối không mất chỗ) */}
      {connection === "reconnecting" && (
        <div
          role="status"
          className="p-md rounded-card border border-accent bg-warning-soft text-body-md text-warning-fg"
        >
          Hệ thống đang kết nối lại. Bạn chưa bị mất chỗ trong hàng đợi, vui lòng giữ nguyên tab này.
        </div>
      )}

      {/* Banner khi đã tới lượt (AC-6) */}
      {state === "ADMITTED" && (
        <AdmitBanner
          expiresAt={snapshot?.expiresAt}
          offsetMs={offsetMs}
          checkoutUrl={`/checkout/${eventId}`}
          onProceed={() => router.push(`/checkout/${eventId}`)}
        />
      )}

      {/* Hiển thị vị trí & tiến trình (AC-5) */}
      <section aria-label="Thông tin vị trí hàng đợi">
        {state === "SOLD_OUT" ? (
          // BR-Q6: hết vé hẳn thì không còn vị trí để hiển thị; dùng nội dung chuẩn và mời vào waitlist.
          <div className="flex flex-col items-center gap-md">
            <QueueStatusPanel
              state="SOLD_OUT"
              connectionState={connection}
              offsetMs={offsetMs}
              className="w-full"
              onJoinWaitlist={
                waitlistState.kind === "joined" ||
                waitlistState.kind === "already_joined" ||
                waitlistState.kind === "joining"
                  ? undefined
                  : () => {
                      void handleJoinWaitlist();
                    }
              }
            />
            {waitlistState.kind === "joining" ? (
              <p role="status" className="text-body-sm text-fg-muted">
                {t("waiting.waitlistJoining")}
              </p>
            ) : null}
            {waitlistState.kind === "joined" || waitlistState.kind === "already_joined" ? (
              <div
                role="status"
                className="w-full rounded-card border border-border bg-surface-subtle p-md text-center text-body-md text-fg"
              >
                {waitlistState.kind === "already_joined"
                  ? t("waiting.waitlistAlreadyJoined")
                  : t("waiting.waitlistJoined")}
              </div>
            ) : null}
            {waitlistState.kind === "error" ? (
              <p
                role="alert"
                className="w-full rounded-card border border-danger bg-danger-soft p-md text-center text-body-md text-danger"
              >
                {waitlistState.message}
              </p>
            ) : null}
          </div>
        ) : state === "EXPIRED" || state === "DROPPED" || state === "UNKNOWN" || state === "RECONNECTING" ? (
          // Các trạng thái không còn vị trí để hiển thị: dùng thông điệp chuẩn, không giả "đang cập nhật".
          <div className="flex flex-col items-center gap-md">
            <QueueStatusPanel state={state} connectionState={connection} offsetMs={offsetMs} className="w-full" />
            {state !== "RECONNECTING" ? (
              <Button
                variant="secondary"
                onClick={() => {
                  clearQueueToken(eventId);
                  window.location.reload();
                }}
              >
                Xếp hàng lại
              </Button>
            ) : null}
          </div>
        ) : (
          <QueuePosition
            state={state}
            rank={snapshot?.rank ?? null}
            etaSeconds={snapshot?.etaSeconds ?? null}
            initialRank={initialRank}
            transport={transport}
            pollAfterMs={snapshot?.pollAfterMs}
            connection={connection}
            isShuffling={isShuffling}
          />
        )}
      </section>

      {/* Hướng dẫn an toàn */}
      <footer className="p-md rounded-card bg-surface-subtle text-body-sm text-fg-muted border border-border">
        <p className="font-medium text-fg mb-xs">Lưu ý khi chờ đợi:</p>
        <ul className="list-disc list-inside space-y-1">
          <li>Trang sẽ tự động cập nhật theo nhịp của hệ thống, không cần bấm F5.</li>
          <li>Khi tới lượt, bạn sẽ được tự động chuyển sang trang chọn vé và giữ chỗ.</li>
          <li>Mỗi suất mua vé có thời hạn tối đa 15 phút.</li>
        </ul>
      </footer>

      {/* Drawer Trợ lý AI (EV-185, EVF-115) */}
      <ChatPanel
        eventId={eventId}
        eventTitle={eventTitle}
        queueToken={token}
        isOpen={isAssistantOpen}
        onClose={() => setIsAssistantOpen(false)}
      />
    </div>
  );
}
