"use client";

import Link from "next/link";

import { CtaSpotlight } from "@/components/landing/cta-spotlight";
import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export function FinalCtaSection() {
  return (
    <section
      id="start"
      className="relative scroll-mt-20 border-t border-glitch-border/60"
      aria-labelledby="cta-heading"
      style={{ backgroundColor: "#060908" }}
    >
      <CtaSpotlight>
        <div className="flex max-w-2xl flex-col items-center text-center">
          <h2
            id="cta-heading"
            className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-5xl md:text-6xl"
          >
            Something great starts with a space.
          </h2>
          <p className="mt-5 text-base leading-relaxed text-glitch-text/80 sm:text-lg">
            Give your people somewhere to gather, share, and make something
            worth coming back to.
          </p>
          <div className="mt-10 flex flex-col items-stretch gap-3 sm:flex-row sm:flex-wrap sm:items-center sm:justify-center">
            <Link
              href="/register"
              className={cn(buttonVariants({ size: "lg" }), "h-11 px-5")}
            >
              Get started with GLITCH
            </Link>
            <a
              href="#product"
              className={cn(
                buttonVariants({ size: "lg", variant: "outline" }),
                "h-11 px-5",
              )}
            >
              Explore the experience
            </a>
          </div>
        </div>
      </CtaSpotlight>
    </section>
  );
}
