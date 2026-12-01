"use client";

import Image from "next/image";
import Link from "next/link";
import { useEffect, useRef, useSyncExternalStore, type CSSProperties } from "react";

import { Sprite } from "@/components/cosmetics/sprite";
import { useMotionBudget } from "@/hooks/use-motion-budget";
import { useT } from "@/i18n/provider";
import {
  UNIVERSE,
  UNIVERSE_THEMES,
  isUniverseTheme,
  particleField,
  type ParticleKind,
  type UniverseTheme,
} from "@/lib/auth/universe-themes";
import { cn } from "@/lib/utils";

/* The visitor's own pick, kept per device; the season decides otherwise. */
const STORE_KEY = "glitch.auth.universe";
const listeners = new Set<() => void>();
function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}
function readPick(): UniverseTheme | null {
  try {
    const v = localStorage.getItem(STORE_KEY);
    return isUniverseTheme(v) ? v : null;
  } catch {
    return null;
  }
}
function savePick(t: UniverseTheme) {
  try {
    localStorage.setItem(STORE_KEY, t);
  } catch {
    /* private mode: the pick lasts this page only */
  }
  listeners.forEach((l) => l());
}

/** Film grain: one tiny SVG noise tile, no image request. */
const GRAIN =
  "url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='160' height='160'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.9' numOctaves='2' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)' opacity='0.55'/%3E%3C/svg%3E\")";

const SEED: Record<ParticleKind, number> = { star: 7, petal: 11, bubble: 13, rain: 17, mote: 19, ember: 23 };

/** Moves a layer with the pointer by its depth (0 far .. 1 near). */
function depthStyle(depth: number): CSSProperties {
  return {
    transform: `translate3d(calc(var(--uv-mx, 0) * ${Math.round(depth * 26)}px), calc(var(--uv-my, 0) * ${Math.round(depth * 18)}px), 0)`,
  };
}

/**
 * The left side of the sign-in pages: a living scene of the GLITCH
 * universe in one of six themes (the season's by default; the visitor may
 * pick another). Backdrop art, ambient particles, PVFX sprites and floating
 * community cards move at different depths with the pointer. Reduced motion
 * (or a hidden tab) stills everything; small screens get a short band with
 * the backdrop and the slogan only.
 */
export function LivingUniverse({ initial, className }: { initial: UniverseTheme; className?: string }) {
  const t = useT();
  const pick = useSyncExternalStore(subscribe, readPick, () => null);
  const theme = UNIVERSE[pick ?? initial];
  const budget = useMotionBudget();
  const still = budget === "minimal";
  const root = useRef<HTMLElement>(null);

  // Pointer parallax, one style write per frame, desktop pointers only.
  useEffect(() => {
    const el = root.current;
    if (!el || still || !window.matchMedia("(pointer: fine)").matches) return;
    let raf = 0;
    let mx = 0;
    let my = 0;
    const onMove = (e: PointerEvent) => {
      const r = el.getBoundingClientRect();
      mx = ((e.clientX - r.left) / r.width) * 2 - 1;
      my = ((e.clientY - r.top) / r.height) * 2 - 1;
      if (!raf)
        raf = requestAnimationFrame(() => {
          raf = 0;
          el.style.setProperty("--uv-mx", mx.toFixed(3));
          el.style.setProperty("--uv-my", my.toFixed(3));
        });
    };
    const onLeave = () => {
      el.style.setProperty("--uv-mx", "0");
      el.style.setProperty("--uv-my", "0");
    };
    window.addEventListener("pointermove", onMove, { passive: true });
    el.addEventListener("pointerleave", onLeave);
    return () => {
      window.removeEventListener("pointermove", onMove);
      el.removeEventListener("pointerleave", onLeave);
      if (raf) cancelAnimationFrame(raf);
      onLeave();
    };
  }, [still]);

  const particles = particleField(theme.particles.count, SEED[theme.particles.kind]);

  return (
    <section
      ref={root}
      aria-label={t("auth.universe.label")}
      data-theme-universe={theme.id}
      data-testid="living-universe"
      className={cn("relative isolate overflow-hidden bg-[#05060a] text-white", still && "uv-still", className)}
      style={{ "--uv-tint": theme.tint, "--uv-deep": theme.deep } as CSSProperties}
    >
      {/* 1. Backdrop artwork, colour-graded, slow drift; cross-fades on a theme change. */}
      <div key={theme.id} className="absolute -inset-[4%] motion-safe:animate-[uv-fade_900ms_ease-out]" style={depthStyle(0.15)} aria-hidden>
        <div className="uv-drift absolute inset-0">
          <Image
            src={theme.photo}
            alt=""
            fill
            priority
            quality={80}
            sizes="(min-width: 1024px) 56vw, 100vw"
            className="object-cover"
            style={{ objectPosition: theme.focus, filter: theme.grade }}
          />
        </div>
        {/* Theme light: a tint wash over the art and a deep horizon. */}
        <div className="absolute inset-0 mix-blend-soft-light" style={{ background: "var(--uv-tint)", opacity: 0.35 }} />
        <div
          className="absolute inset-0"
          style={{
            background:
              "radial-gradient(120% 70% at 50% 110%, color-mix(in oklab, var(--uv-deep) 85%, transparent), transparent 60%), radial-gradient(90% 60% at 15% 0%, color-mix(in oklab, var(--uv-tint) 22%, transparent), transparent 70%)",
          }}
        />
      </div>

      {/* 2. Ambient particles. */}
      <div className="pointer-events-none absolute inset-0" style={depthStyle(0.35)} aria-hidden>
        {particles.map((p, i) => (
          <span
            key={`${theme.id}-${i}`}
            className={cn("uv-particle", `uv-${theme.particles.kind}`, i % 2 === 1 && "max-lg:hidden")}
            style={
              {
                left: `${(p.x * 100).toFixed(2)}%`,
                top: `${(p.y * 100).toFixed(2)}%`,
                "--uv-s": (0.5 + p.size).toFixed(2),
                animationDelay: `${(-p.delay * 18).toFixed(2)}s`,
                animationDuration: `${(theme.particles.kind === "rain" ? 0.9 + p.duration * 0.7 : 9 + p.duration * 10).toFixed(2)}s`,
              } as CSSProperties
            }
          />
        ))}
      </div>

      {/* 3. Living sprites from the cosmetics library (desktop). */}
      <div className="pointer-events-none absolute inset-0 hidden lg:block" aria-hidden>
        {theme.sprites.map((s) => (
          <div key={`${theme.id}-${s.asset}`} className="absolute" style={{ left: `${s.x * 100}%`, top: `${s.y * 100}%`, ...depthStyle(s.depth) }}>
            <Sprite asset={s.asset} scale={s.scale} className="-translate-x-1/2 -translate-y-1/2 [image-rendering:pixelated]" style={{ filter: s.filter }} />
          </div>
        ))}
      </div>

      {/* 4. Floating community cards (desktop). */}
      <div className="pointer-events-none absolute inset-0 hidden xl:block" aria-hidden>
        {theme.cards.map((c, i) => (
          <div key={`${theme.id}-${c.topic}`} className="absolute" style={{ left: `${c.x * 100}%`, top: `${c.y * 100}%`, ...depthStyle(c.depth) }}>
            <figure
              className="uv-float -translate-x-1/2 rounded-[3px] bg-[#f5f1e8] p-1.5 pb-0 shadow-[0_24px_48px_-12px_rgba(0,0,0,0.7)]"
              style={{ rotate: `${c.rotate}deg`, animationDelay: `${-i * 2.3}s` } as CSSProperties}
            >
              <div className="relative h-[5.5rem] w-32 overflow-hidden rounded-[2px]">
                <Image src={`/topics/${c.topic}.webp`} alt="" fill sizes="128px" quality={70} className="object-cover" />
              </div>
              <figcaption className="truncate px-0.5 py-1.5 font-display text-[11px] font-semibold tracking-tight text-[#2a2522]">
                # {t(`topics.labels.${c.topic}`)}
              </figcaption>
            </figure>
          </div>
        ))}
      </div>

      {/* 5. Grain, and the fades that blend the art into the page. */}
      <div className="pointer-events-none absolute inset-0 opacity-[0.09] mix-blend-overlay" style={{ backgroundImage: GRAIN }} aria-hidden />
      <div className="pointer-events-none absolute inset-0 bg-[linear-gradient(to_top,#05060a_0%,rgba(5,6,10,0.55)_32%,transparent_62%)]" aria-hidden />
      <div className="pointer-events-none absolute inset-y-0 right-0 hidden w-24 bg-[linear-gradient(to_left,var(--glitch-bg),transparent)] lg:block" aria-hidden />

      {/* 6. Foreground. */}
      <div className="relative z-10 flex h-full flex-col justify-between p-5 sm:p-8 lg:p-12 xl:p-14">
        <Link
          href="/"
          className="w-fit font-brand text-xl font-semibold tracking-tight text-white drop-shadow focus-visible:rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/70 lg:text-2xl"
        >
          GLITCH
        </Link>

        <div className="space-y-5 lg:space-y-7">
          <div>
            <p className="font-display text-[2rem] leading-[0.95] font-semibold tracking-tight text-balance text-white drop-shadow-[0_4px_24px_rgba(0,0,0,0.55)] sm:text-5xl xl:text-6xl">
              {t("auth.universe.sloganLead")} <span className="uv-shimmer">{t("auth.universe.sloganWord")}</span>
            </p>
            {/* A live frequency line under the slogan. */}
            <svg className="mt-3 h-6 w-48 overflow-visible sm:w-64" viewBox="0 0 256 24" aria-hidden>
              <path
                className="uv-wave"
                d="M0 12 Q8 2 16 12 T32 12 T48 12 T64 12 T80 12 T96 12 T112 12 T128 12 T144 12 T160 12 T176 12 T192 12 T208 12 T224 12 T240 12 T256 12 T272 12 T288 12"
                fill="none"
                stroke="var(--uv-tint)"
                strokeWidth="2"
                strokeLinecap="round"
              />
            </svg>
          </div>

          <div className="hidden items-center gap-3 lg:flex">
            <div role="radiogroup" aria-label={t("auth.universe.pick")} className="flex items-center gap-1.5">
              {UNIVERSE_THEMES.map((id) => {
                const on = id === theme.id;
                const spec = UNIVERSE[id];
                return (
                  <button
                    key={id}
                    type="button"
                    role="radio"
                    aria-checked={on}
                    aria-label={t(`auth.universe.themes.${id}`)}
                    title={t(`auth.universe.themes.${id}`)}
                    onClick={() => savePick(id)}
                    className={cn(
                      "relative size-7 overflow-hidden rounded-full ring-1 ring-white/25 outline-none transition focus-visible:ring-2 focus-visible:ring-white",
                      on ? "scale-110 ring-2" : "opacity-70 hover:opacity-100",
                    )}
                    style={on ? ({ "--tw-ring-color": spec.tint } as CSSProperties) : undefined}
                    data-testid="universe-theme"
                    data-theme-id={id}
                  >
                    <Image src={spec.photo} alt="" fill sizes="28px" quality={50} className="object-cover" style={{ filter: spec.grade }} />
                  </button>
                );
              })}
            </div>
            <p className="text-xs font-medium tracking-wide text-white/75" aria-live="polite">
              {t(`auth.universe.themes.${theme.id}`)}
              {theme.id === initial ? <span className="text-white/45"> · {t("auth.universe.season")}</span> : null}
            </p>
          </div>
        </div>
      </div>
    </section>
  );
}
