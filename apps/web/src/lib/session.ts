/** Kho phien dang nhap (access + refresh token + user) o trinh duyet (AC-1, AC-7).
 *
 * Khoa dong bang: `ef_token` (access, giu ten cu de tuong thich nguoc), `ef_refresh`, `ef_user` (JSON).
 * Mac dinh ghi localStorage; "ghi nho toi" tat -> sessionStorage (cung khoa, doc local truoc).
 * Token van o web storage (nguoi dung da duyet cho task nay); an toan XSS la no ky thuat da ghi nhan. */

export type Role = "buyer" | "organizer" | "moderator" | "ops";

export interface SessionUser {
  id: string;
  role: Role;
  email?: string;
}

export interface Session {
  accessToken: string;
  refreshToken: string | null;
  user: SessionUser;
  /** Han access token theo DONG HO MAY KHACH luc nhan (Date.now() + expires_in*1000). Thieu -> dung exp cua JWT. */
  expiresAt?: number;
}

export type SessionPersist = "local" | "session";

/** Su kien window phat ra khi phien doi trong cung tab (tab khac dung `storage`). */
export const SESSION_EVENT = "ef:session";

const K_ACCESS = "ef_token";
const K_REFRESH = "ef_refresh";
const K_USER = "ef_user";
const K_EXPIRES = "ef_expires_at";

function store(kind: SessionPersist): Storage | null {
  if (typeof window === "undefined") return null;
  try {
    return kind === "local" ? window.localStorage : window.sessionStorage;
  } catch {
    // Che do rieng tu / cookie bi chan co the nem khi truy cap storage.
    return null;
  }
}

/** AC-6 (X-14): chi 4 role backend biet; role khac (gia mao/"admin") -> phien khong hop le. */
const ROLES: ReadonlySet<string> = new Set<Role>(["buyer", "organizer", "moderator", "ops"]);
export function isRole(v: unknown): v is Role {
  return typeof v === "string" && ROLES.has(v);
}

type StoreRead = { kind: "absent" } | { kind: "invalid" } | { kind: "ok"; session: Session };

/** "Co mat" = co ca ef_token va ef_user. Co mat nhung hong (JSON loi, role la) -> invalid (khong roi xuong kho kia). */
function readStore(s: Storage | null): StoreRead {
  if (!s) return { kind: "absent" };
  let accessToken: string | null;
  let rawUser: string | null;
  try {
    accessToken = s.getItem(K_ACCESS);
    rawUser = s.getItem(K_USER);
  } catch {
    // X-4: doc kho bi chan (extension/quota) -> coi nhu khong co mat, roi xuong kho kia.
    return { kind: "absent" };
  }
  if (!accessToken || !rawUser) return { kind: "absent" };
  try {
    const user = JSON.parse(rawUser) as SessionUser | null;
    if (!user || typeof user !== "object" || typeof user.id !== "string" || !isRole(user.role)) return { kind: "invalid" };
    const rawExp = Number(s.getItem(K_EXPIRES));
    return {
      kind: "ok",
      session: {
        accessToken,
        refreshToken: s.getItem(K_REFRESH) || null,
        user,
        ...(Number.isFinite(rawExp) && rawExp > 0 ? { expiresAt: rawExp } : {}),
      },
    };
  } catch {
    return { kind: "invalid" };
  }
}

/** Kho dau tien "co mat" (local truoc, roi session) quyet dinh phien; null khi khong kho nao co mat. */
function activeStore(): { kind: SessionPersist; read: StoreRead } | null {
  for (const kind of ["local", "session"] as const) {
    const read = readStore(store(kind));
    if (read.kind !== "absent") return { kind, read };
  }
  return null;
}

function wipe(s: Storage | null) {
  if (!s) return;
  try {
    s.removeItem(K_ACCESS);
    s.removeItem(K_REFRESH);
    s.removeItem(K_USER);
    s.removeItem(K_EXPIRES);
  } catch {
    /* bo qua */
  }
}

function notify() {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new Event(SESSION_EVENT));
}

/** Doc phien hien tai (localStorage truoc, roi sessionStorage); null khi chua dang nhap hoac du lieu hong. */
export function getSession(): Session | null {
  const s = peekSession();
  if (s) observeUser(s.user.id);
  return s;
}

/** Nhu getSession nhung KHONG doi chieu `ef:lastuid` (khong ghi gi ca): dung cho lop mang (api-client). */
export function peekSession(): Session | null {
  const a = activeStore();
  return a?.read.kind === "ok" ? a.read.session : null;
}

/** Phien dang nam o kho nao (de refresh giu nguyen che do "ghi nho"). */
export function getSessionPersist(): SessionPersist | null {
  const a = activeStore();
  return a?.read.kind === "ok" ? a.kind : null;
}

/** User id cua phien gan nhat TRONG TAB NAY (sessionStorage, cung pham vi voi khoa luong mua ve). Con lai sau khi phien
 *  het han (G-4) de nhan ra nguoi dung KHAC dang nhap tiep (H-2). Khong chua token. */
const K_LAST_UID = "ef:lastuid";

/** Tab nay quan sat user `uid` dang luu o kho dung chung: khac `ef:lastuid` cua CHINH tab nay (tab khac da doi user)
 *  -> xoa khoa luong mua ve cua tab nay. Chua co lastuid -> nhan user, khong xoa. Chi cham sessionStorage cua tab
 *  (buy-flow + lastuid), khong bao gio cham khoa dang nhap, khong notify, khong goi getSession (tranh de quy). */
function observeUser(uid: string): void {
  try {
    if (typeof window === "undefined" || !uid) return;
    const ss = window.sessionStorage;
    const prev = ss.getItem(K_LAST_UID);
    if (prev === uid) return;
    if (prev) clearBuyFlowStorage();
    ss.setItem(K_LAST_UID, uid);
  } catch {
    /* bo qua */
  }
}

function reconcileBuyFlowOwner(nextUid: string): void {
  try {
    if (typeof window === "undefined") return;
    // Uu tien lastuid cua tab nay; chua co thi dung user dang luu (nguoi dung khac dang nhap tiep trong tab moi).
    const prev = window.sessionStorage.getItem(K_LAST_UID) ?? peekSession()?.user.id;
    if (prev && nextUid && prev !== nextUid) clearBuyFlowStorage();
    if (nextUid) window.sessionStorage.setItem(K_LAST_UID, nextUid);
  } catch {
    /* bo qua */
  }
}

/** Tab khac doi user (su kien `storage` cho khoa dang nhap): doi chieu voi lastuid cua tab nay. Khong co phien -> bo qua (G-4). */
let storageObserved = false;
function observeStorageEvents(): void {
  if (storageObserved || typeof window === "undefined") return;
  storageObserved = true;
  window.addEventListener("storage", (e: StorageEvent) => {
    if (e.key !== null && e.key !== K_USER && e.key !== K_ACCESS) return;
    const s = peekSession();
    if (s) observeUser(s.user.id);
  });
}
observeStorageEvents();

export function setSession(session: Session, opts: { persist?: SessionPersist } = {}): void {
  reconcileBuyFlowOwner(session.user.id);
  const persist = opts.persist ?? "local";
  const target = store(persist);
  const other = store(persist === "local" ? "session" : "local");
  let written = !target;
  if (target) {
    // Ghi gia tri moi TRUOC; neu setItem nem giua chung thi khoi phuc gia tri cu (khong de mat phien).
    const keys = [K_ACCESS, K_REFRESH, K_USER, K_EXPIRES];
    const snapshot = new Map<string, string | null>();
    try {
      for (const k of keys) snapshot.set(k, target.getItem(k));
    } catch {
      /* bo qua */
    }
    try {
      target.setItem(K_ACCESS, session.accessToken);
      if (session.refreshToken) target.setItem(K_REFRESH, session.refreshToken);
      else target.removeItem(K_REFRESH);
      target.setItem(K_USER, JSON.stringify(session.user));
      if (session.expiresAt) target.setItem(K_EXPIRES, String(session.expiresAt));
      else target.removeItem(K_EXPIRES);
      written = true;
    } catch {
      // Day bo nho / bi chan: khoi phuc ban cu, KHONG xoa kho con lai.
      for (const [k, v] of snapshot) {
        try {
          if (v === null) target.removeItem(k);
          else target.setItem(k, v);
        } catch {
          /* bo qua */
        }
      }
    }
  }
  // Chi xoa ban sao cu o kho con lai sau khi ghi thanh cong.
  if (written && target) wipe(other);
  notify();
}

/** Tang moi lan dang xuat/xoa phien: refresh dang bay phai bo ket qua neu epoch doi (F-12). */
let sessionEpoch = 0;
export function getSessionEpoch(): number {
  return sessionEpoch;
}

/** AC-2: refresh token da POST va co cau tra loi (2xx/400/401/403, body hong) hoac bi huy 120 s thi KHONG bao gio POST lai
 *  tu tab nay. Ghi o sessionStorage (pham vi tab, con sau reload), chi luu bam FNV-1a 32 bit (khong luu token), toi da 16
 *  muc moi nhat. Doc/ghi loi hoac du lieu hong -> coi nhu rong (giu hanh vi cu), khong bao gio nem.
 *  Va cham bam (~16/2^32 moi lan refresh) chi gay AUTH_REQUIRED (dang nhap lai), khong gay POST hay lo token. */
const K_REFRESH_USED = "ef:rt:used";
const REFRESH_USED_MAX = 16;

function refreshHash(token: string): string {
  let h = 0x811c9dc5;
  for (let i = 0; i < token.length; i++) {
    h ^= token.charCodeAt(i);
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h.toString(16);
}

function readRefreshUsed(): string[] {
  try {
    const raw = store("session")?.getItem(K_REFRESH_USED);
    if (!raw) return [];
    const arr: unknown = JSON.parse(raw);
    return Array.isArray(arr) ? arr.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}

/** Danh dau refresh token da dung (moi nhat o cuoi; danh dau lai -> chuyen len moi nhat; vuot 16 -> bo cu nhat). */
export function markRefreshUsed(token: string): void {
  if (!token) return;
  const h = refreshHash(token);
  const list = readRefreshUsed().filter((x) => x !== h);
  list.push(h);
  while (list.length > REFRESH_USED_MAX) list.shift();
  try {
    store("session")?.setItem(K_REFRESH_USED, JSON.stringify(list));
  } catch {
    /* bo qua */
  }
}

export function isRefreshUsed(token: string | null | undefined): boolean {
  if (!token) return false;
  return readRefreshUsed().includes(refreshHash(token));
}

/** Xoa khoa dang nhap CHI o kho dang giu dung refresh token `token` (khong cham buy-flow, ef:lastuid, kho giu token khac).
 *  Chi tang epoch khi kho dang quyet dinh phien (kho dau tien co mat) bi xoa; co xoa gi thi notify. */
export function clearSessionHoldingRefresh(token: string): void {
  if (!token) return;
  const active = activeStore()?.kind ?? null;
  let wiped = false;
  let activeWiped = false;
  for (const kind of ["local", "session"] as const) {
    const s = store(kind);
    let held = false;
    try {
      held = s?.getItem(K_REFRESH) === token;
    } catch {
      held = false;
    }
    if (!held) continue;
    wipe(s);
    wiped = true;
    if (kind === active) activeWiped = true;
  }
  if (activeWiped) sessionEpoch += 1;
  if (wiped) notify();
}

/** Refresh token tho tu ca hai kho (khong phu thuoc ef_user con nguyen ven) - de logout van thu hoi duoc (F-15). */
export function getStoredRefreshToken(): string | null {
  for (const kind of ["local", "session"] as const) {
    try {
      const v = store(kind)?.getItem(K_REFRESH);
      if (v) return v;
    } catch {
      /* bo qua */
    }
  }
  return null;
}

/** Tien to khoa sessionStorage cua luong mua ve; xoa khi dang xuat de nguoi dung sau khong doc duoc (F-17). */
const BUY_FLOW_PREFIXES = [
  "ef:queue:token:",
  "evenflow_hold_",
  "evenflow_order_",
  "ef:issue:",
  "ef:pay:",
  "ef:hold:",
  "ef:signals:",
  "ef:turnstile:",
];

export function clearBuyFlowStorage(): void {
  try {
    if (typeof window === "undefined") return;
    const ss = window.sessionStorage;
    for (let i = ss.length - 1; i >= 0; i--) {
      const key = ss.key(i);
      if (key && BUY_FLOW_PREFIXES.some((p) => key.startsWith(p))) ss.removeItem(key);
    }
  } catch {
    /* bo qua */
  }
}

/** Xoa phien. Mac dinh CHI xoa khoa dang nhap (het han/refresh hong khong duoc lam mat khoa idempotency va hold dang
 *  mua - G-4); chi dang xuat chu dong moi truyen `{ buyFlow: true }`. */
export function clearSession(opts: { buyFlow?: boolean } = {}): void {
  sessionEpoch += 1;
  wipe(store("local"));
  wipe(store("session"));
  if (opts.buyFlow) {
    clearBuyFlowStorage();
    try {
      if (typeof window !== "undefined") window.sessionStorage.removeItem(K_LAST_UID);
    } catch {
      /* bo qua */
    }
  }
  notify();
}

/** Phan hoi IdentityResponse (login / refresh / google). `token` la alias cu cua `access_token`. */
export interface IdentityTokens {
  id: string;
  email?: string;
  role: string;
  access_token?: string;
  token?: string;
  refresh_token?: string;
  expires_in?: number;
}

/** Dung Session tu phan hoi identity; `prev` giu lai email khi refresh khong tra email. */
export function sessionFromIdentity(res: IdentityTokens, prev?: SessionUser | null): Session | null {
  const accessToken = res.access_token ?? res.token;
  if (!accessToken) return null;
  const email = res.email ?? prev?.email;
  const id = res.id ?? prev?.id ?? "";
  // AC-6: role la/thieu -> role cu (hop le, CUNG user id), neu khong thi buyer (it quyen nhat; server van kiem role).
  const role: Role = isRole(res.role) ? res.role : prev && isRole(prev.role) && prev.id === id ? prev.role : "buyer";
  const expiresAt =
    typeof res.expires_in === "number" && res.expires_in > 0 ? Date.now() + res.expires_in * 1000 : undefined;
  return {
    accessToken,
    ...(expiresAt ? { expiresAt } : {}),
    refreshToken: res.refresh_token ?? null,
    user: {
      id,
      role,
      ...(email ? { email } : {}),
    },
  };
}
