# EV-176 — Biên bản Code Review độc lập

- Reviewer: AI Senior Auditor
- Diff reviewed: `develop...HEAD` (working tree trước khi commit)
- Trạng thái: **PASS** (0 BLOCKER, 0 MAJOR, 2 MINOR ghi nhận)

## 1. Checklist Bất biến EventFlow

- [x] **Zero oversell (`BR-O1`)**: Không chạm `ticketing`, `hold.lua`, `release.lua` hay DB schema.
- [x] **Không sửa DB ngoài transaction / không gọi 3rd-party sync trong DB tx**: Chỉ gọi `antibot` qua HTTP client timeout ngắn fail-open ngoài transaction Redis Lua.
- [x] **Idempotency (`BR-Q3`, `BR-O5`, `BR-O6`, `BR-O7`)**: `join.lua` giữ nguyên nhánh idempotent đầu script (cả với user `slow_lane`, đã kiểm qua `TestTichHop_SlowLane_PreAndPostT0Ordering`).
- [x] **Leader fencing (`BR-Q5.1`)**: `shuffle.lua` giữ nguyên kiểm tra `leader_epoch` đầu tiên và cờ `shuffled == '1'` thứ hai trước mọi lệnh ghi; `admit.lua` giữ nguyên.
- [x] **Trust boundary gateway & Turnstile server-side**: Token Turnstile (kể cả fallback mock ở local) luôn được gửi về server để `services/antibot` (`evaluate_join.go`) xác minh; phản hồi `slow_lane` không bị lộ ra HTTP JSON (shadow mode). Không lộ secret/port mới.
- [x] **Structured JSON log, không log PII (`EVF-15`)**: Log `slow_lane` ở `handler.go` chỉ ghi `"event"` và `"slow_lane": true` — không ghi `identityID`, IP hay token thô.
- [x] **Web contracts**: Giữ `force-dynamic` cho `/api/healthz` & `/api/readyz`, giữ `__eventflowWebReadiness__` (xác nhận qua `gates.sh` C4.3 & C4.5). Không hard-code màu (chỉ dùng token `tokens.css`), đủ `role`/`aria-*`, đủ key `vi`/`en`.
- [x] **Trung thực với test**: 0 `.skip`/`.only`/`.todo`/`.fixme` mới (xác nhận qua C4.2), không hạ ngưỡng coverage, không nới assertion test cũ.
- [x] **Phạm vi file**: Toàn bộ 16 file sửa + 7 file code/test mới khớp 1-1 `plan.md`; `services/antibot`, `services/ticketing`, `services/gateway`, `09-Quy_trinh_vibe_coding.md` không bị chạm.

## 2. Findings

### BLOCKER
- Không có.

### MAJOR
- Không có.

### MINOR
1. `apps/web/src/components/queue/waiting-room.tsx`: `useEffect` gọi `initQueueToken` có `t` trong dependency array vì gán `setChallengeNotice(t("waiting.challengeError"))`. Nếu người dùng đã lưu `localStorage["eventflow-locale"] = "en"`, lần chuyển `vi → en` sau mount của `LocaleProvider` sẽ đổi reference `t` một lần và có thể gọi lại `initQueueToken` (dù server idempotent theo `BR-Q3` và token đã được lưu trong `sessionStorage` nếu join lần 1 đã xong). **Đề xuất cải thiện sau (nếu cần):** lưu `challengeNotice` dưới dạng boolean hoặc `MessageKey` và gọi `t(...)` lúc render để loại `t` khỏi dependency array.
2. `apps/web/src/components/queue/turnstile-widget.test.tsx`: 2 lời gọi trực tiếp `captured.opts?.["expired-callback"]?.()` và `error-callback` phát cảnh báo React `act(...)` trên stderr (test vẫn pass). **Đề xuất:** bọc 2 lời gọi callback trong `act(() => ...)` ở lần dọn dẹp test tiếp theo.
