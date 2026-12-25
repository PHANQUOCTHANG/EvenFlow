import { render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import * as useAuthHook from "@/hooks/use-auth";
import type { AuthUser } from "@/hooks/use-auth";
import { RoleGuard } from "./RoleGuard";

const pushMock = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: pushMock }),
}));

vi.mock("@/hooks/use-auth", () => ({
  useAuth: vi.fn(),
}));

type AuthState = ReturnType<typeof useAuthHook.useAuth>;

/** Trang thai useAuth day du kieu: chi khai bao phan khac mac dinh. */
function authState(overrides: Partial<AuthState> & { user?: AuthUser | null } = {}): AuthState {
  const user = overrides.user ?? null;
  const role = user?.role ?? null;
  return {
    user,
    token: user ? "token" : null,
    loading: false,
    isAuthenticated: !!user,
    role,
    isBuyer: role === "buyer",
    isOrganizer: role === "organizer",
    isModerator: role === "moderator",
    isOps: role === "ops",
    hasRole: () => false,
    logout: vi.fn(),
    ...overrides,
  };
}

describe("RoleGuard", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("renders loading spinner while auth state is resolving", () => {
    vi.mocked(useAuthHook.useAuth).mockReturnValue(authState({ loading: true }));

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
    vi.mocked(useAuthHook.useAuth).mockReturnValue(authState());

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
    vi.mocked(useAuthHook.useAuth).mockReturnValue(
      authState({
        user: { id: "u1", role: "buyer", email: "b@example.com" },
        hasRole: () => false,
      }),
    );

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
    vi.mocked(useAuthHook.useAuth).mockReturnValue(
      authState({
        user: { id: "u2", role: "ops", email: "ops@example.com" },
        hasRole: () => true,
      }),
    );

    render(
      <RoleGuard allowedRoles={["ops"]}>
        <div>Protected Content</div>
      </RoleGuard>,
    );

    expect(screen.getByText("Protected Content")).toBeInTheDocument();
    expect(pushMock).not.toHaveBeenCalled();
  });
});
