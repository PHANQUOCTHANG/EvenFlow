import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { TiltCard3D } from "./tilt-card-3d";

describe("TiltCard3D", () => {
  it("kich hoat nghieng 3D khi con tro di chuyen va tra ve phang khi roi khoi", () => {
    const { container } = render(
      <TiltCard3D>
        <div>Nội dung thẻ</div>
      </TiltCard3D>,
    );

    expect(screen.getByText("Nội dung thẻ")).toBeInTheDocument();

    const tiltWrapper = container.querySelector("[data-tilt-active]") as HTMLElement;
    expect(tiltWrapper).toHaveAttribute("data-tilt-active", "false");

    vi.spyOn(tiltWrapper, "getBoundingClientRect").mockReturnValue({
      x: 0,
      y: 0,
      left: 0,
      top: 0,
      width: 200,
      height: 100,
      right: 200,
      bottom: 100,
      toJSON: () => ({}),
    });

    fireEvent.pointerMove(tiltWrapper, { clientX: 160, clientY: 20, pointerType: "mouse" });
    expect(tiltWrapper).toHaveAttribute("data-tilt-active", "true");
    expect(tiltWrapper.style.transform).toContain("rotateX(");

    fireEvent.pointerLeave(tiltWrapper);
    expect(tiltWrapper).toHaveAttribute("data-tilt-active", "false");
  });

  it("khong nghieng khi dat disabled", () => {
    const { container } = render(
      <TiltCard3D disabled>
        <div>Thẻ tĩnh</div>
      </TiltCard3D>,
    );

    const tiltWrapper = container.querySelector("[data-tilt-active]") as HTMLElement;
    vi.spyOn(tiltWrapper, "getBoundingClientRect").mockReturnValue({
      x: 0,
      y: 0,
      left: 0,
      top: 0,
      width: 200,
      height: 100,
      right: 200,
      bottom: 100,
      toJSON: () => ({}),
    });

    fireEvent.pointerMove(tiltWrapper, { clientX: 150, clientY: 50, pointerType: "mouse" });
    expect(tiltWrapper).toHaveAttribute("data-tilt-active", "false");
  });
});
