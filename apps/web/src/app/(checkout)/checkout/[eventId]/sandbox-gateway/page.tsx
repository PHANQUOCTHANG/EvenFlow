import type { Metadata } from "next";

import { SandboxGatewayView } from "@/components/checkout/sandbox-gateway-view";
import { parseSandboxRef } from "@/lib/sandbox-gateway";

interface PageProps {
  params: Promise<{ eventId: string }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

export const metadata: Metadata = {
  title: "Cổng thanh toán giả lập | EventFlow",
  robots: {
    index: false,
    follow: false,
  },
};

/** Cong gia lap cho phuong thuc sandbox (EV-150): goi webhook thay cho cong that roi quay ve trang ket qua. */
export default async function SandboxGatewayPage({ params, searchParams }: PageProps) {
  const { eventId } = await params;
  const query = await searchParams;

  return <SandboxGatewayView eventId={eventId} paymentRef={parseSandboxRef(query)} />;
}
