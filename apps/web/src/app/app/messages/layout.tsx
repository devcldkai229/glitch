import type { ReactNode } from "react";

import { MessagesLayout } from "@/components/social/messages-layout";

/** Friends and 1:1 direct messages (GL-ADR-031); the inbox stays mounted across conversations. */
export default function MessagesSegmentLayout({ children }: { children: ReactNode }) {
  return <MessagesLayout>{children}</MessagesLayout>;
}
