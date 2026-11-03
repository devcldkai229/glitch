import { Suspense } from "react";

import { NotificationCenter } from "@/components/notification/notification-center";

export default function NotificationsPage() {
  return (
    <div className="flex min-h-0 flex-1 flex-col bg-[#0d1015]">
      <Suspense
        fallback={
          <p className="p-6 text-sm text-glitch-muted">Loading activity…</p>
        }
      >
        <NotificationCenter />
      </Suspense>
    </div>
  );
}
