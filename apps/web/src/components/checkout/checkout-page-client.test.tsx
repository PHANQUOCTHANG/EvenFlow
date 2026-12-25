import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { CheckoutPageClient } from "./checkout-page-client";

vi.mock("@/components/event/event-loader", () => ({
  EventLoader: ({
    eventId,
    children,
  }: {
    eventId: string;
    children: (event: { id: string; title: string }) => React.ReactNode;
  }) => <div data-testid="event-loader">{children({ id: eventId, title: "Mock Event" })}</div>,
}));

vi.mock("@/components/checkout/checkout-view", () => ({
  CheckoutView: ({ event }: { event: { id: string; title: string } }) => (
    <div data-testid="checkout-view">
      {event.id}:{event.title}
    </div>
  ),
}));

describe("CheckoutPageClient", () => {
  it("loads event via EventLoader and passes it to CheckoutView", () => {
    render(<CheckoutPageClient eventId="evt-42" />);

    expect(screen.getByTestId("event-loader")).toBeInTheDocument();
    expect(screen.getByTestId("checkout-view")).toHaveTextContent("evt-42:Mock Event");
  });
});
