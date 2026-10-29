"use client";

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ReactNode,
} from "react";

import type {
  CommunityPreview,
  ConversationPreview,
  HomeDataset,
} from "@/data/home/types";

export type ShellNotice = {
  title: string;
  description: string;
} | null;

export type HomeSelection =
  | { type: "conversation"; id: string }
  | { type: "community"; id: string }
  | null;

type ShellContextValue = {
  dataset: HomeDataset;
  searchOpen: boolean;
  /** Monotonic id bumped each time search opens — remount dialog body. */
  searchSession: number;
  setSearchOpen: (open: boolean) => void;
  openSearch: () => void;
  notice: ShellNotice;
  showNotice: (title: string, description: string) => void;
  clearNotice: () => void;
  selection: HomeSelection;
  selectConversation: (id: string | null) => void;
  selectCommunity: (id: string | null) => void;
  selectedConversation: ConversationPreview | null;
  selectedCommunity: CommunityPreview | null;
};

const ShellContext = createContext<ShellContextValue | null>(null);

export function ShellProvider({
  dataset,
  children,
}: {
  dataset: HomeDataset;
  children: ReactNode;
}) {
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchSession, setSearchSession] = useState(0);
  const [notice, setNotice] = useState<ShellNotice>(null);
  const [selection, setSelection] = useState<HomeSelection>(null);

  const openSearch = useCallback(() => {
    setSearchSession((n) => n + 1);
    setSearchOpen(true);
  }, []);

  const showNotice = useCallback((title: string, description: string) => {
    setNotice({ title, description });
  }, []);

  const clearNotice = useCallback(() => setNotice(null), []);

  const selectConversation = useCallback((id: string | null) => {
    setSelection(id ? { type: "conversation", id } : null);
  }, []);

  const selectCommunity = useCallback((id: string | null) => {
    setSelection(id ? { type: "community", id } : null);
  }, []);

  const selectedConversation = useMemo(() => {
    if (selection?.type !== "conversation") return null;
    return (
      dataset.conversations.find((c) => c.id === selection.id) ?? null
    );
  }, [dataset.conversations, selection]);

  const selectedCommunity = useMemo(() => {
    if (selection?.type !== "community") return null;
    return (
      dataset.communities.find((c) => c.id === selection.id) ??
      dataset.discover.find((c) => c.id === selection.id) ??
      null
    );
  }, [dataset.communities, dataset.discover, selection]);

  const value = useMemo(
    () => ({
      dataset,
      searchOpen,
      searchSession,
      setSearchOpen,
      openSearch,
      notice,
      showNotice,
      clearNotice,
      selection,
      selectConversation,
      selectCommunity,
      selectedConversation,
      selectedCommunity,
    }),
    [
      dataset,
      searchOpen,
      searchSession,
      openSearch,
      notice,
      showNotice,
      clearNotice,
      selection,
      selectConversation,
      selectCommunity,
      selectedConversation,
      selectedCommunity,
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
