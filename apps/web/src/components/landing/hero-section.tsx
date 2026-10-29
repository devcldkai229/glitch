"use client";

import Link from "next/link";
import { motion, useReducedMotion } from "motion/react";
import { ChevronDown } from "lucide-react";

import { HeroCubesBackground } from "@/components/landing/hero-cubes-background";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export function HeroSection() {
  const reduced = useReducedMotion();

  return (
    <section
      id="hero"
      className="relative flex min-h-[100svh] flex-col justify-center overflow-hidden pt-14"
      aria-labelledby="hero-heading"
    >
      <div className="pointer-events-none absolute inset-0 z-0" aria-hidden>
        <HeroCubesBackground />
        <div className="absolute inset-0 bg-gradient-to-b from-glitch-bg/40 via-transparent to-glitch-bg" />
        <div className="absolute inset-x-0 bottom-0 h-40 bg-gradient-to-t from-glitch-bg to-transparent" />
      </div>

      <div className="relative z-10 mx-auto flex w-full max-w-6xl flex-col items-start px-4 py-24 sm:px-6 lg:px-8">
        <motion.p
          initial={reduced ? false : { opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.45 }}
          className="mb-5 font-mono text-xs tracking-[0.18em] text-glitch-muted"
        >
          GLITCH / A NEW KIND OF COMMUNITY SPACE
        </motion.p>

        <motion.h1
          id="hero-heading"
          initial={reduced ? false : { opacity: 0, y: 16 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.5, delay: 0.05 }}
          className="max-w-3xl font-display text-[clamp(2.5rem,6vw,4.75rem)] leading-[1.05] font-semibold tracking-tight text-glitch-text"
        >
          Make room for your people.
        </motion.h1>

        <motion.p
          initial={reduced ? false : { opacity: 0, y: 16 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.5, delay: 0.12 }}
          className="mt-6 max-w-xl text-base leading-relaxed text-glitch-muted sm:text-lg"
        >
          Build communities around what matters. Keep conversations organized,
          connect in real time, and give great ideas a place to grow.
        </motion.p>

        <motion.div
          initial={reduced ? false : { opacity: 0, y: 16 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.5, delay: 0.18 }}
          className="mt-10 flex flex-wrap items-center gap-3"
        >
          <Link
            href="/register"
            className={cn(buttonVariants({ size: "lg" }), "h-11 px-5 text-sm")}
          >
            Create your space
          </Link>
          <a
            href="#product"
            className={cn(
              buttonVariants({ size: "lg", variant: "outline" }),
              "h-11 px-5 text-sm",
            )}
          >
            Explore GLITCH
          </a>
        </motion.div>

        <motion.p
          initial={reduced ? false : { opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={{ duration: 0.5, delay: 0.28 }}
          className="mt-4 text-sm text-glitch-muted/80"
        >
          Your next community starts here.
        </motion.p>
      </div>

      <a
        href="#product"
        className="absolute bottom-8 left-1/2 z-10 flex -translate-x-1/2 flex-col items-center gap-1 text-glitch-muted transition-colors hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        aria-label="Scroll to product experience"
      >
        <span className="text-xs tracking-wide">Scroll</span>
        <ChevronDown className="size-4 animate-bounce motion-reduce:animate-none" />
      </a>
    </section>
  );
}
