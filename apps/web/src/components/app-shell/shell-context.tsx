"use client";

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from "react";

export type ShellNotice = {
  title: string;
  description: string;
} | null;

type ShellContextValue = {
  searchOpen: boolean;
  /** Monotonic id bumped each time search opens — remount dialog body. */
  searchSession: number;
  setSearchOpen: (open: boolean) => void;
  openSearch: () => void;
  notice: ShellNotice;
  showNotice: (title: string, description: string) => void;
  clearNotice: () => void;
};

const ShellContext = createContext<ShellContextValue | null>(null);

export function ShellProvider({ children }: { children: ReactNode }) {
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchSession, setSearchSession] = useState(0);
  const [notice, setNotice] = useState<ShellNotice>(null);

  const openSearch = useCallback(() => {
    setSearchSession((n) => n + 1);
    setSearchOpen(true);
  }, []);

  const showNotice = useCallback((title: string, description: string) => {
    setNotice({ title, description });
  }, []);

  const clearNotice = useCallback(() => setNotice(null), []);

  const value = useMemo(
    () => ({
      searchOpen,
      searchSession,
      setSearchOpen,
      openSearch,
      notice,
      showNotice,
      clearNotice,
    }),
    [
      searchOpen,
      searchSession,
      openSearch,
      notice,
      showNotice,
      clearNotice,
    ],
  );

  return (
    <ShellContext.Provider value={value}>{children}</ShellContext.Provider>
  );
}

export function useShell() {
  const ctx = useContext(ShellContext);
  if (!ctx) {
    throw new Error("useShell must be used within ShellProvider");
  }
  return ctx;
}
