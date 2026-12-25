import { describe, expect, it } from "vitest";
// @ts-expect-error next.config.mjs is plain JS without type declarations
import nextConfig from "../../next.config.mjs";

// DEF-SEC-001 (EV-202): every web page must send anti-clickjacking and basic hardening headers
// (OWASP A05 Security Misconfiguration). The gateway already sends some; the web tier sent none.
describe("next.config security headers (DEF-SEC-001)", () => {
  async function headersFor(path: string): Promise<Record<string, string>> {
    expect(typeof nextConfig.headers).toBe("function");
    const rules: Array<{ source: string; headers: Array<{ key: string; value: string }> }> = await nextConfig.headers();
    const out: Record<string, string> = {};
    for (const rule of rules) {
      const re = new RegExp("^" + rule.source.replace(/\/:path\*$/, "(/.*)?") + "$");
      if (re.test(path)) for (const h of rule.headers) out[h.key.toLowerCase()] = h.value;
    }
    return out;
  }

  it.each(["/", "/checkout/evt-1", "/waiting/evt-1", "/auth/sign-in"])("%s forbids framing and sniffing", async (path) => {
    const h = await headersFor(path);
    expect(h["x-frame-options"]).toBe("DENY");
    expect(h["content-security-policy"]).toMatch(/frame-ancestors 'none'/);
    expect(h["x-content-type-options"]).toBe("nosniff");
    expect(h["referrer-policy"]).toBe("strict-origin-when-cross-origin");
  });

  it("keeps the standalone output and hides x-powered-by", () => {
    expect(nextConfig.output).toBe("standalone");
    expect(nextConfig.poweredByHeader).toBe(false);
  });
});
