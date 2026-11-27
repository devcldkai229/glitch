"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { SessionProvider } from "next-auth/react";
import { ThemeProvider } from "next-themes";
import { useState } from "react";

import { Toaster } from "@/components/ui/sonner";
import { RealtimeProvider } from "@/providers/realtime-provider";
import { SessionGuard } from "@/providers/session-guard";
import { VoiceProvider } from "@/providers/voice-provider";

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
          </RealtimeProvider>
          <Toaster position="bottom-right" richColors closeButton />
        </QueryClientProvider>
      </SessionProvider>
    </ThemeProvider>
  );
}
