"use client";

import { cn } from "@/lib/cn";

export type PasswordStrengthLevel = "empty" | "weak" | "fair" | "good" | "strong";

export interface PasswordStrengthResult {
  score: 0 | 1 | 2 | 3 | 4;
  level: PasswordStrengthLevel;
  label: string;
  hints: string[];
}

/** Danh gia do manh mat khau theo 4 tieu chi co ban; khong goi mang hay thu vien ngoai. */
export function evaluatePasswordStrength(password: string): PasswordStrengthResult {
  if (!password) {
    return { score: 0, level: "empty", label: "", hints: [] };
  }

  const hints: string[] = [];
  let passed = 0;

  if (password.length >= 8) {
    passed += 1;
  } else {
    hints.push("Ít nhất 8 ký tự");
  }

  if (/[a-z]/.test(password) && /[A-Z]/.test(password)) {
    passed += 1;
  } else {
    hints.push("Kết hợp chữ hoa và chữ thường");
  }

  if (/\d/.test(password)) {
    passed += 1;
  } else {
    hints.push("Có ít nhất 1 chữ số");
  }

  if (/[^A-Za-z0-9]/.test(password) || password.length >= 12) {
    passed += 1;
  } else {
    hints.push("Thêm ký tự đặc biệt hoặc dùng từ 12 ký tự");
  }

  const score = Math.max(1, Math.min(4, passed)) as 1 | 2 | 3 | 4;

  const meta: Record<1 | 2 | 3 | 4, { level: PasswordStrengthLevel; label: string }> = {
    1: { level: "weak", label: "Yếu" },
    2: { level: "fair", label: "Trung bình" },
    3: { level: "good", label: "Khá tốt" },
    4: { level: "strong", label: "Rất mạnh" },
  };

  return {
    score,
    level: meta[score].level,
    label: meta[score].label,
    hints,
  };
}

const BAR_COLOR: Record<1 | 2 | 3 | 4, string> = {
  1: "bg-danger",
  2: "bg-accent",
  3: "bg-primary",
  4: "bg-success",
};

const LABEL_COLOR: Record<1 | 2 | 3 | 4, string> = {
  1: "text-danger",
  2: "text-warning-fg",
  3: "text-primary",
  4: "text-success",
};

/** Thanh do do manh mat khau 4 nac dung token semantic, ho tro dark/light va screen reader. */
export function PasswordStrengthBar({
  password,
  className,
}: {
  password: string;
  className?: string;
}) {
  const result = evaluatePasswordStrength(password);
  if (result.score === 0) return null;

  const activeScore = result.score as 1 | 2 | 3 | 4;
  const primaryHint =
    result.hints[0] ?? "Mật khẩu đáp ứng tốt các tiêu chí an toàn tài khoản.";

  return (
    <div
      className={cn("space-y-1.5", className)}
      data-strength-level={result.level}
    >
      <div className="flex items-center justify-between text-[12px] font-semibold">
        <span className="text-fg-muted">Độ mạnh mật khẩu</span>
        <span className={LABEL_COLOR[activeScore]}>{result.label}</span>
      </div>

      <div
        role="meter"
        aria-label={`Độ mạnh mật khẩu: ${result.label}`}
        aria-valuemin={0}
        aria-valuemax={4}
        aria-valuenow={result.score}
        aria-valuetext={result.label}
        className="grid grid-cols-4 gap-1.5"
      >
        {[1, 2, 3, 4].map((segment) => (
          <span
            key={segment}
            aria-hidden="true"
            className={cn(
              "h-1.5 rounded-full transition-colors duration-200",
              segment <= activeScore ? BAR_COLOR[activeScore] : "bg-neutral-soft",
            )}
          />
        ))}
      </div>

      <p className="text-[12px] text-fg-muted">{primaryHint}</p>
    </div>
  );
}
