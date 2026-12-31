import { OpsEventsClient } from "./events-client";

export const metadata = {
  title: "War room — Vận hành EventFlow",
  description: "Chọn sự kiện để theo dõi phễu, hàng chờ, tồn kho và AI",
};

// So lieu song, tai o client (token o trinh duyet): khong prerender luc build.
export const dynamic = "force-dynamic";

export default function OpsEventsPage() {
  return (
    <div className="mx-auto max-w-5xl space-y-lg py-md">
      <header className="space-y-xs border-b border-border pb-md">
        <h1 className="text-headline-xl font-bold text-fg">War room</h1>
        <p className="text-body-md text-fg-muted">
          Chọn một sự kiện để giám sát phễu chuyển đổi, hàng chờ, tồn kho và điều khiển tức thời.
        </p>
      </header>
      <OpsEventsClient />
    </div>
  );
}
