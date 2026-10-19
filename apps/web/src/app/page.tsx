"use client";

import { motion } from "framer-motion";
import { Sparkles } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Spotlight } from "@/components/ui/spotlight";
import { useUiStore } from "@/stores/ui-store";

export default function Home() {
  const sidebarOpen = useUiStore((state) => state.sidebarOpen);
  const toggleSidebar = useUiStore((state) => state.toggleSidebar);

  return (
    <div className="relative flex flex-1 flex-col items-center justify-center overflow-hidden bg-background px-6">
      <Spotlight className="-top-40 left-0 md:-top-20 md:left-60" fill="white" />
      <motion.main
        initial={{ opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4 }}
        className="relative z-10 flex max-w-xl flex-col items-center gap-6 text-center"
      >
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Sparkles className="size-4" />
          Next.js + shadcn + Aceternity
        </div>
        <h1 className="text-4xl font-semibold tracking-tight">Glitch</h1>
        <p className="text-muted-foreground">
          Stack ready: TanStack Query, Axios, NextAuth, React Hook Form, Zod,
          Framer Motion, Zustand.
        </p>
        <Button onClick={toggleSidebar}>
          Sidebar: {sidebarOpen ? "open" : "closed"}
        </Button>
      </motion.main>
    </div>
  );
}
