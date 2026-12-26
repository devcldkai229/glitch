"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { SessionProvider } from "next-auth/react";
import { ThemeProvider } from "next-themes";
import { useState } from "react";

import { CosmeticsFx } from "@/components/cosmetics/fx-layer";
import { Toaster } from "@/components/ui/sonner";
import { backoffMs } from "@/lib/realtime/routing";
import { RealtimeProvider } from "@/providers/realtime-provider";
import { SessionGuard } from "@/providers/session-guard";
import { VoiceProvider } from "@/providers/voice-provider";
import { useVoiceStore } from "@/stores/voice-store";

export function AppProviders({ children }: { children: React.ReactNode }) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 60 * 1000,
            refetchOnWindowFocus: false,
            // Fresh data arrives through realtime invalidations, not retries/polls.
            retry: 1,
            // Random delay: a crowd that failed together must not retry together.
            retryDelay: (attempt) => 250 + backoffMs(attempt),
          },
        },
      }),
  );

  return (
    <ThemeProvider attribute="class" defaultTheme="dark" themes={["dark", "light"]} enableSystem disableTransitionOnChange>
      <SessionProvider refetchInterval={5 * 60}>
        <SessionGuard />
        <QueryClientProvider client={queryClient}>
          <RealtimeProvider>
            <VoiceProvider>{children}</VoiceProvider>
            <CosmeticsFx />
          </RealtimeProvider>
          <AppToaster />
        </QueryClientProvider>
      </SessionProvider>
    </ThemeProvider>
  );
}

/** Toasts sit above the voice call bar while a call is on (it occupies the bottom edge). */
function AppToaster() {
  const inCall = useVoiceStore((s) => s.status !== "idle");
  return <Toaster position="bottom-right" richColors closeButton offset={inCall ? { bottom: 96, right: 24 } : undefined} />;
}
