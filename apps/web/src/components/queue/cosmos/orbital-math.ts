import type { ConnectionState, QueueState } from "@/components/queue/queue-status-panel";
import type { QueueTransport } from "@/hooks/use-queue-status";

export type CosmosVisualState =
  | "LOBBY"
  | "SHUFFLING"
  | "QUEUED"
  | "QUEUED_SSE"
  | "ADMITTED"
  | "RECONNECTING"
  | "SOLD_OUT"
  | "EXPIRED";

export type RgbTuple = readonly [number, number, number];

export interface OrbitalParticle {
  angle: number;
  radius: number;
  yOffset: number;
  size: number;
  ringIndex: 0 | 1 | 2;
  speedFactor: number;
  brightness: number;
  isStarfield: boolean;
}

export interface Point3D {
  x: number;
  y: number;
  z: number;
}

export interface ProjectedPoint {
  x: number;
  y: number;
  z: number;
  scale: number;
  alpha: number;
  visible: boolean;
}

export interface CosmosConfig {
  primaryRgb: RgbTuple;
  secondaryRgb: RgbTuple;
  coreRgb: RgbTuple;
  orbitSpeed: number;
  cameraZ: number;
  portalScale: number;
  ringSpread: number;
  caption: string;
  subcaption: string;
}

export function lerp(a: number, b: number, t: number): number {
  return a + (b - a) * t;
}

export function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

export function lerpRgb(a: RgbTuple, b: RgbTuple, t: number): [number, number, number] {
  return [
    Math.round(lerp(a[0], b[0], t)),
    Math.round(lerp(a[1], b[1], t)),
    Math.round(lerp(a[2], b[2], t)),
  ];
}

export function rgbString(rgb: RgbTuple, alpha = 1): string {
  return `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${clamp(alpha, 0, 1)})`;
}

/** Chuyen trang thai nghiep vu + ket noi thanh trang thai thi giac cua vu tru 3D. */
export function resolveCosmosState(
  state: QueueState,
  opts: {
    isShuffling?: boolean;
    transport?: QueueTransport;
    connection?: ConnectionState;
  } = {},
): CosmosVisualState {
  const { isShuffling = false, transport = "idle", connection = "live" } = opts;

  if (state === "ADMITTED") return "ADMITTED";
  if (state === "SOLD_OUT") return "SOLD_OUT";
  if (state === "EXPIRED" || state === "DROPPED") return "EXPIRED";
  if (state === "RECONNECTING" || connection !== "live") return "RECONNECTING";
  if (isShuffling) return "SHUFFLING";
  if (state === "QUEUED") {
    return transport === "sse" ? "QUEUED_SSE" : "QUEUED";
  }
  return "LOBBY";
}

/** Tinh ti le tien trinh that (0..1). Thieu hoac khong hop le -> null (khong ve tien trinh gia). */
export function computeProgressRatio(
  rank: number | null | undefined,
  initialRank: number | null | undefined,
): number | null {
  if (
    typeof initialRank !== "number" ||
    !Number.isInteger(initialRank) ||
    initialRank <= 0 ||
    typeof rank !== "number" ||
    !Number.isInteger(rank) ||
    rank < 0
  ) {
    return null;
  }
  const cleared = clamp(initialRank - rank, 0, initialRank);
  return clamp(cleared / initialRank, 0, 1);
}

/** Cau hinh khong gian 3D cho tung trang thai — toi gian, nhat quan voi token EventFlow. */
export function getCosmosConfig(
  visualState: CosmosVisualState,
  progress: number | null,
): CosmosConfig {
  switch (visualState) {
    case "LOBBY":
      return {
        primaryRgb: [124, 118, 255],
        secondaryRgb: [165, 180, 252],
        coreRgb: [139, 135, 245],
        orbitSpeed: 0.24,
        cameraZ: 9.8,
        portalScale: 1.0,
        ringSpread: 1.0,
        caption: "Quỹ đạo công bằng · Chờ mở bán",
        subcaption: "Mọi người vào trước T0 cùng quay trên một quỹ đạo bình đẳng",
      };
    case "SHUFFLING":
      return {
        primaryRgb: [240, 179, 85],
        secondaryRgb: [139, 135, 245],
        coreRgb: [248, 203, 118],
        orbitSpeed: 2.1,
        cameraZ: 8.1,
        portalScale: 1.32,
        ringSpread: 0.72,
        caption: "Đang xáo trộn thứ tự công bằng (T0)",
        subcaption: "Hệ thống đang cấp số thứ tự ngẫu nhiên cho toàn phòng chờ",
      };
    case "QUEUED": {
      const cameraZ = progress === null ? 8.6 : lerp(9.4, 6.3, progress);
      const portalScale = progress === null ? 1.05 : lerp(1.0, 1.35, progress);
      return {
        primaryRgb: [91, 85, 231],
        secondaryRgb: [165, 180, 252],
        coreRgb: [139, 135, 245],
        orbitSpeed: 0.36,
        cameraZ,
        portalScale,
        ringSpread: 0.94,
        caption: "Đang tiến gần cổng sân khấu",
        subcaption: "Vị trí của bạn đang dịch chuyển theo nhịp điều tiết của hệ thống",
      };
    }
    case "QUEUED_SSE":
      return {
        primaryRgb: [69, 199, 138],
        secondaryRgb: [124, 118, 255],
        coreRgb: [110, 231, 183],
        orbitSpeed: 0.54,
        cameraZ: 5.9,
        portalScale: 1.42,
        ringSpread: 0.88,
        caption: "Cận lượt · Đồng bộ trực tiếp (SSE)",
        subcaption: "Đang ở quỹ đạo trong cùng, chuẩn bị mở cổng chọn vé",
      };
    case "ADMITTED":
      return {
        primaryRgb: [69, 199, 138],
        secondaryRgb: [240, 179, 85],
        coreRgb: [167, 243, 208],
        orbitSpeed: 0.42,
        cameraZ: 5.1,
        portalScale: 1.85,
        ringSpread: 1.32,
        caption: "Cổng sân khấu đã mở · Đến lượt bạn!",
        subcaption: "Suất mua 15 phút đã sẵn sàng",
      };
    case "RECONNECTING":
      return {
        primaryRgb: [240, 179, 85],
        secondaryRgb: [148, 163, 184],
        coreRgb: [240, 179, 85],
        orbitSpeed: 0.08,
        cameraZ: 9.2,
        portalScale: 0.92,
        ringSpread: 1.05,
        caption: "Đang kết nối lại · Vị trí được giữ nguyên",
        subcaption: "Giữ nguyên tab này trong lúc khôi phục tín hiệu",
      };
    case "SOLD_OUT":
      return {
        primaryRgb: [100, 116, 139],
        secondaryRgb: [148, 163, 184],
        coreRgb: [148, 163, 184],
        orbitSpeed: 0.05,
        cameraZ: 10.6,
        portalScale: 0.7,
        ringSpread: 1.12,
        caption: "Đợt mở bán đã hết vé",
        subcaption: "Không còn suất vào thanh toán",
      };
    case "EXPIRED":
      return {
        primaryRgb: [148, 163, 184],
        secondaryRgb: [100, 116, 139],
        coreRgb: [148, 163, 184],
        orbitSpeed: 0.06,
        cameraZ: 10.4,
        portalScale: 0.74,
        ringSpread: 1.1,
        caption: "Phiên xếp hàng đã kết thúc",
        subcaption: "Bạn có thể xếp hàng lại từ đầu",
      };
  }
}

/** PRNG tat dinh (Mulberry32) de dam bao ket qua giong nhau giua cac lan render & test. */
function createSeededRandom(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) | 0;
    let t = Math.imul(state ^ (state >>> 15), 1 | state);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const RING_RADII: readonly [number, number, number] = [2.1, 3.25, 4.45];

/** Sinh danh sach hat quy dao 3D va sao nen toi gian. */
export function generateOrbitalParticles(count = 320, seed = 20261216): OrbitalParticle[] {
  const rand = createSeededRandom(seed);
  const particles: OrbitalParticle[] = [];

  for (let i = 0; i < count; i++) {
    const isStarfield = i >= Math.floor(count * 0.72);
    const ringIndex = (i % 3) as 0 | 1 | 2;
    const baseRadius = isStarfield
      ? 5.6 + rand() * 6.5
      : RING_RADII[ringIndex] + (rand() - 0.5) * 0.24;

    particles.push({
      angle: rand() * Math.PI * 2,
      radius: baseRadius,
      yOffset: isStarfield ? (rand() - 0.5) * 5.2 : (rand() - 0.5) * 0.14,
      size: isStarfield ? 0.9 + rand() * 1.1 : 1.4 + rand() * 1.8,
      ringIndex,
      speedFactor: isStarfield ? 0.18 + rand() * 0.22 : 0.75 + rand() * 0.5,
      brightness: isStarfield ? 0.28 + rand() * 0.42 : 0.58 + rand() * 0.42,
      isStarfield,
    });
  }

  return particles;
}

/** Xoay diem 3D theo thu tu Euler X -> Y -> Z. */
export function rotatePoint3D(
  x: number,
  y: number,
  z: number,
  rx: number,
  ry: number,
  rz: number,
): Point3D {
  // Rotate X
  const cosX = Math.cos(rx);
  const sinX = Math.sin(rx);
  const y1 = y * cosX - z * sinX;
  const z1 = y * sinX + z * cosX;

  // Rotate Y
  const cosY = Math.cos(ry);
  const sinY = Math.sin(ry);
  const x2 = x * cosY + z1 * sinY;
  const z2 = -x * sinY + z1 * cosY;

  // Rotate Z
  const cosZ = Math.cos(rz);
  const sinZ = Math.sin(rz);
  const x3 = x2 * cosZ - y1 * sinZ;
  const y3 = x2 * sinZ + y1 * cosZ;

  return { x: x3, y: y3, z: z2 };
}

/** Chieu phoi canh 3D -> toa do man hinh 2D. */
export function projectPoint3D(
  x: number,
  y: number,
  z: number,
  width: number,
  height: number,
  cameraZ: number,
  fov = 460,
): ProjectedPoint {
  const depth = cameraZ - z;
  if (depth <= 0.35) {
    return { x: width / 2, y: height / 2, z, scale: 0, alpha: 0, visible: false };
  }
  const scale = fov / (fov + depth * 54);
  const px = width / 2 + x * 54 * scale;
  const py = height / 2 + y * 54 * scale;
  const alpha = clamp(1.25 - depth / 17, 0.12, 1);

  return { x: px, y: py, z, scale, alpha, visible: true };
}
