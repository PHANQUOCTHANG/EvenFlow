import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

const TOKENS_PATH = path.resolve(process.cwd(), "src/styles/tokens.css");

describe("tokens.css Tailwind v4 container scale", () => {
  it("dinh nghia --max-width-xs..2xl >= 20rem de khong bi --spacing-* de thanh 4px..48px", () => {
    const css = readFileSync(TOKENS_PATH, "utf8");

    const expectedRem: Array<[string, number]> = [
      ["--max-width-xs", 20],
      ["--max-width-sm", 24],
      ["--max-width-md", 28],
      ["--max-width-lg", 32],
      ["--max-width-xl", 36],
      ["--max-width-2xl", 42],
      ["--max-width-content", 75],
    ];

    for (const [token, minRem] of expectedRem) {
      const match = css.match(new RegExp(`${token}:\\s*([\\d.]+)rem\\s*;`));
      expect(match, `Thieu token ${token} trong tokens.css`).not.toBeNull();
      expect(Number(match?.[1])).toBe(minRem);
    }
  });
});
