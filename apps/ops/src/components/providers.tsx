"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useEffect, useState, type ReactNode } from "react";
import { Toaster } from "sonner";

import { usePref, useT } from "@/i18n";

export function Providers({ children }: { children: ReactNode }) {
  const [client] = useState(() => new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 10_000, refetchOnWindowFocus: false } } }));
  const [theme] = usePref("ops.theme", "dark");
  const { locale } = useT();
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    document.documentElement.lang = locale;
  }, [theme, locale]);
  return (
    <QueryClientProvider client={client}>
      {children}
      <Toaster position="bottom-right" theme={theme === "light" ? "light" : "dark"} closeButton />
    </QueryClientProvider>
  );
}
