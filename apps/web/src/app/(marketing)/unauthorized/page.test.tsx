/**
 * Test cho trang /unauthorized — EV-188 code review M1 (plan §7).
 *
 * Trang chua dich (tieng Viet). Goc trang van tu khai bao lang="vi" (khong dua vao <main lang="vi"> cua
 * PublicShell); neu khong, khi nguoi dung chon English (<html lang="en">) screen reader doc tieng Viet
 * bang giong Anh (WCAG 3.1.2).
 */
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import UnauthorizedPage from "./page";

const mockLogout = vi.fn();
const mockUseAuth = vi.fn();

vi.mock("@/hooks/use-auth", () => ({
  useAuth: () => mockUseAuth(),
}));

beforeEach(() => {
  mockLogout.mockClear();
  mockUseAuth.mockReturnValue({ user: null, logout: mockLogout });
  document.documentElement.setAttribute("lang", "en");
});

afterEach(() => {
  document.documentElement.setAttribute("lang", "vi");
});

describe("UnauthorizedPage — lang (EV-188 M1)", () => {
  it('phan tu goc cua trang co lang="vi"', () => {
    const { container } = render(<UnauthorizedPage />);
    expect(container.firstElementChild).toHaveAttribute("lang", "vi");
  });

  it("html lang = en: tieu de 403 co ngon ngu hieu luc la vi", () => {
    render(<UnauthorizedPage />);
    const heading = screen.getByRole("heading", { level: 1, name: /403/ });
    expect(heading.closest("[lang]")?.getAttribute("lang")).toBe("vi");
  });

  it("displays authenticated user role, events link, and invokes logout on button click", () => {
    mockUseAuth.mockReturnValue({
      user: { id: "u1", role: "buyer", identifier: "buyer@example.com", otpVerified: true },
      logout: mockLogout,
    });

    render(<UnauthorizedPage />);
    expect(screen.getByText(/vai trò: buyer/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Khám phá sự kiện" })).toHaveAttribute("href", "/events");

    fireEvent.click(screen.getByRole("button", { name: "Đổi tài khoản khác" }));
    expect(mockLogout).toHaveBeenCalledTimes(1);
  });

  it("hien nut quay ve workspace phu hop theo vai tro dang nhap", () => {
    mockUseAuth.mockReturnValue({
      user: { id: "u-org", role: "organizer", identifier: "org@example.com", otpVerified: true },
      logout: mockLogout,
    });

    render(<UnauthorizedPage />);

    expect(screen.getByRole("link", { name: "Khám phá sự kiện" })).toHaveAttribute("href", "/events");
    expect(screen.getByRole("link", { name: "Về không gian Organizer" })).toHaveAttribute(
      "href",
      "/organizer/events",
    );
  });

  it("hien loi tat ve trung tam Ops khi dang nhap voi vai tro ops", () => {
    mockUseAuth.mockReturnValue({
      user: { id: "u-ops", role: "ops", identifier: "ops@example.com", otpVerified: true },
      logout: mockLogout,
    });

    render(<UnauthorizedPage />);

    expect(screen.getByRole("link", { name: "Về trung tâm Ops" })).toHaveAttribute(
      "href",
      "/ops/events",
    );
  });
});
