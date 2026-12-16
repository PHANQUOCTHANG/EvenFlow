import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

/** @type {import('next').NextConfig} */
const nextConfig = {
  // standalone: image nho, khoi dong nhanh. Quan trong vi pre-warm truoc gio mo
  // ban khong duoc phu thuoc vao pod khoi dong cham.
  output: "standalone",
  // outputFileTracingRoot: path.join(__dirname, "../.."),
  reactStrictMode: true,
  poweredByHeader: false,
  // DEF-SEC-001 (EV-202): chong clickjacking + header co ban (OWASP A05). CSP chi gom cac
  // chi thi khong anh huong script/style cua Next (frame-ancestors, base-uri, object-src);
  // CSP day du (script-src nonce) la viec rieng.
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Content-Security-Policy", value: "frame-ancestors 'none'; base-uri 'self'; object-src 'none'" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Permissions-Policy", value: "camera=(self), microphone=(), geolocation=()" },
        ],
      },
    ];
  },
};

export default nextConfig;
