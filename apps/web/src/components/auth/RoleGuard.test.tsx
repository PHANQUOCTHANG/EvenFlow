import { render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import * as useAuthHook from "@/hooks/use-auth";
import { RoleGuard } from "./RoleGuard";

const pushMock = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock }),
}));

vi.mock("@/hooks/use-auth", () => ({
  useAuth: vi.fn(),
}));

describe("RoleGuard", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("renders loading spinner while auth state is resolving", () => {
    vi.mocked(useAuthHook.useAuth).mockReturnValue({
      user: null,
      loading: true,
      isAuthenticated: false,
      hasRole: () => false,
      logout: vi.fn(),
      refreshUser: vi.fn(),
    });

    const { container } = render(
      <RoleGuard allowedRoles={["ops"]}>
        <div>Protected</div>
      </RoleGuard>,
    );

    expect(screen.queryByText("Protected")).not.toBeInTheDocument();
    expect(container.querySelector(".animate-spin")).toBeInTheDocument();
    expect(pushMock).not.toHaveBeenCalled();
  });

  it("redirects unauthenticated user to sign-in with current path", async () => {
    vi.mocked(useAuthHook.useAuth).mockReturnValue({
      user: null,
      loading: false,
      isAuthenticated: false,
      hasRole: () => false,
      logout: vi.fn(),
      refreshUser: vi.fn(),
    });

    render(
      <RoleGuard allowedRoles={["ops"]} fallback={<div>Fallback</div>}>
        <div>Protected</div>
      </RoleGuard>,
    );

    expect(screen.getByText("Fallback")).toBeInTheDocument();
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith(expect.stringMatching(/^\/auth\/sign-in\?redirect=/));
    });
  });

  it("redirects authenticated user without required role to redirectTo", async () => {
    vi.mocked(useAuthHook.useAuth).mockReturnValue({
      user: { id: "u1", role: "buyer", identifier: "b@example.com", otpVerified: true },
      loading: false,
      isAuthenticated: true,
      hasRole: () => false,
      logout: vi.fn(),
      refreshUser: vi.fn(),
    });

    render(
      <RoleGuard allowedRoles={["ops"]} redirectTo="/forbidden">
        <div>Protected</div>
      </RoleGuard>,
    );

    expect(screen.queryByText("Protected")).not.toBeInTheDocument();
    await waitFor(() => {
      expect(pushMock).toHaveBeenCalledWith("/forbidden");
    });
  });

  it("renders children when user is authenticated and holds allowed role", () => {
    vi.mocked(useAuthHook.useAuth).mockReturnValue({
      user: { id: "u2", role: "ops", identifier: "ops@example.com", otpVerified: true },
      loading: false,
      isAuthenticated: true,
      hasRole: () => true,
      logout: vi.fn(),
      refreshUser: vi.fn(),
    });

    render(
      <RoleGuard allowedRoles={["ops"]}>
        <div>Protected Content</div>
      </RoleGuard>,
    );

    expect(screen.getByText("Protected Content")).toBeInTheDocument();
    expect(pushMock).not.toHaveBeenCalled();
  });
});
