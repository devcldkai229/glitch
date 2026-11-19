import type { Metadata } from "next";

import { ConnectionLab } from "@/components/realtime/connection-lab";

export const metadata: Metadata = {
  title: "Connection Lab · GLITCH",
};

export default function ConnectionLabPage() {
  return <ConnectionLab />;
}
