/**
 * Chọn đường dẫn chuyển hướng an toàn sau khi đăng nhập (từ query `?redirect=...`).
 *
 * Chặn Open Redirect (OWASP):
 * - Chỉ chấp nhận đường dẫn tương đối bắt đầu bằng `/` (không phải `//` hay `/\`).
 * - Không chứa ký tự điều khiển (`\r`, `\n`, `\t`, NUL).
 * - Khi phân giải với origin giả định, phải giữ nguyên origin đó.
 * - Không chuyển ngược lại vào `/auth/*` để tránh vòng lặp đăng nhập.
 */
const DUMMY_ORIGIN = "https://eventflow.invalid";
const CONTROL_CHARS = /[\u0000-\u001f\u007f]/;

export function getSafeRedirectTarget(search: string, fallback = "/events"): string {
  if (!search) return fallback;

  let raw: string | null = null;
  try {
    raw = new URLSearchParams(search).get("redirect");
  } catch {
    return fallback;
  }

  if (!raw) return fallback;
  const candidate = raw.trim();

  if (
    !candidate.startsWith("/") ||
    candidate.startsWith("//") ||
    candidate.startsWith("/\\") ||
    candidate.includes("\\") ||
    CONTROL_CHARS.test(candidate)
  ) {
    return fallback;
  }

  let parsed: URL;
  try {
    parsed = new URL(candidate, DUMMY_ORIGIN);
  } catch {
    return fallback;
  }

  if (parsed.origin !== DUMMY_ORIGIN) return fallback;
  if (parsed.pathname === "/auth" || parsed.pathname.startsWith("/auth/")) {
    return fallback;
  }

  return `${parsed.pathname}${parsed.search}${parsed.hash}`;
}
