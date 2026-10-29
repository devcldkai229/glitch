"use client";

import { motion, useReducedMotion } from "motion/react";
import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

/** Golden dust / bokeh inside and beside the beam. */
const DUST = [
  { left: "38%", top: "22%", size: 2.5, opacity: 0.55, delay: 0 },
  { left: "34%", top: "30%", size: 1.5, opacity: 0.4, delay: 0.6 },
  { left: "42%", top: "28%", size: 2, opacity: 0.5, delay: 1.1 },
  { left: "36%", top: "38%", size: 1.2, opacity: 0.35, delay: 0.3 },
  { left: "48%", top: "32%", size: 1.5, opacity: 0.45, delay: 1.4 },
  { left: "52%", top: "40%", size: 1, opacity: 0.35, delay: 0.8 },
  { left: "45%", top: "48%", size: 1.8, opacity: 0.4, delay: 1.8 },
  { left: "55%", top: "52%", size: 1.2, opacity: 0.3, delay: 0.5 },
  { left: "40%", top: "55%", size: 1.4, opacity: 0.35, delay: 2.2 },
  { left: "50%", top: "60%", size: 1, opacity: 0.28, delay: 1.0 },
  { left: "58%", top: "36%", size: 1.6, opacity: 0.32, delay: 1.6 },
  { left: "32%", top: "44%", size: 1.3, opacity: 0.3, delay: 2.0 },
] as const;

const APPEAR = {
  fixture: { delay: 0.1, duration: 0.9 },
  bulb: { delay: 0.55, duration: 0.7 },
  cone: { delay: 0.75, duration: 1.1 },
  dust: { delay: 1.15, duration: 0.8 },
  content: { delay: 1.35, duration: 0.7 },
} as const;

/**
 * Cinematic hanging dome lamp + volumetric beam for Final CTA.
 * Entrance: fixture → bulb → cone → dust → content.
 */
export function CtaSpotlight({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  const reduced = useReducedMotion();

  return (
    <div
      className={cn(
        "relative z-0 flex min-h-[82vh] w-full flex-col items-center overflow-hidden sm:min-h-[90vh]",
        className,
      )}
      style={{ backgroundColor: "#060908" }}
    >
      <div className="pointer-events-none absolute inset-0 z-0" aria-hidden>
        {/* Deep green-black vignette */}
        <div
          className="absolute inset-0"
          style={{
            background:
              "radial-gradient(ellipse 65% 55% at 50% 28%, rgba(20, 48, 36, 0.45) 0%, transparent 55%, #060908 100%)",
          }}
        />

        <div className="absolute inset-x-0 top-0 flex justify-center pt-1 sm:pt-3">
          <div className="relative h-[min(74vh,42rem)] w-full max-w-4xl sm:h-[min(80vh,48rem)]">
            <svg
              className="absolute inset-0 h-full w-full overflow-visible"
              viewBox="0 0 400 640"
              preserveAspectRatio="xMidYMin meet"
              fill="none"
            >
              <defs>
                <linearGradient
                  id="cta-spot-cable"
                  x1="0"
                  y1="0"
                  x2="0"
                  y2="1"
                >
                  <stop offset="0%" stopColor="#060908" stopOpacity="0" />
                  <stop offset="40%" stopColor="#3a403c" stopOpacity="0.95" />
                  <stop offset="100%" stopColor="#1e2420" stopOpacity="1" />
                </linearGradient>

                {/* Dome exterior — matte black metal */}
                <radialGradient
                  id="cta-spot-dome-out"
                  cx="38%"
                  cy="32%"
                  r="70%"
                >
                  <stop offset="0%" stopColor="#2a2e2c" />
                  <stop offset="45%" stopColor="#121614" />
                  <stop offset="100%" stopColor="#070908" />
                </radialGradient>

                {/* Dome interior — warm gold */}
                <radialGradient
                  id="cta-spot-dome-in"
                  cx="50%"
                  cy="20%"
                  r="80%"
                >
                  <stop offset="0%" stopColor="#F5E6A8" />
                  <stop offset="40%" stopColor="#D4B85A" />
                  <stop offset="100%" stopColor="#8a7028" />
                </radialGradient>

                <radialGradient id="cta-spot-bulb" cx="50%" cy="40%" r="60%">
                  <stop offset="0%" stopColor="#ffffff" stopOpacity="1" />
                  <stop offset="35%" stopColor="#FFF4C8" stopOpacity="1" />
                  <stop offset="70%" stopColor="#E8CF79" stopOpacity="0.7" />
                  <stop offset="100%" stopColor="#E8CF79" stopOpacity="0" />
                </radialGradient>

                <linearGradient
                  id="cta-spot-cone"
                  x1="0"
                  y1="0"
                  x2="0"
                  y2="1"
                >
                  <stop offset="0%" stopColor="#E8CF79" stopOpacity="0.5" />
                  <stop offset="10%" stopColor="#9cb88a" stopOpacity="0.35" />
                  <stop offset="30%" stopColor="#2f6b4a" stopOpacity="0.28" />
                  <stop offset="55%" stopColor="#1a4a32" stopOpacity="0.14" />
                  <stop offset="80%" stopColor="#0c2418" stopOpacity="0.05" />
                  <stop offset="100%" stopColor="#060908" stopOpacity="0" />
                </linearGradient>

                <linearGradient
                  id="cta-spot-core"
                  x1="0"
                  y1="0"
                  x2="0"
                  y2="1"
                >
                  <stop offset="0%" stopColor="#FFF4C8" stopOpacity="0.55" />
                  <stop offset="18%" stopColor="#E8CF79" stopOpacity="0.28" />
                  <stop offset="45%" stopColor="#3d7a55" stopOpacity="0.12" />
                  <stop offset="100%" stopColor="#060908" stopOpacity="0" />
                </linearGradient>

                <linearGradient
                  id="cta-spot-ray"
                  x1="0"
                  y1="0"
                  x2="0"
                  y2="1"
                >
                  <stop offset="0%" stopColor="#FFF4C8" stopOpacity="0.35" />
                  <stop offset="35%" stopColor="#7aaf88" stopOpacity="0.1" />
                  <stop offset="100%" stopColor="#060908" stopOpacity="0" />
                </linearGradient>

                <filter
                  id="cta-spot-soft"
                  x="-18%"
                  y="-5%"
                  width="136%"
                  height="115%"
                  colorInterpolationFilters="sRGB"
                >
                  <feGaussianBlur in="SourceGraphic" stdDeviation="16" />
                </filter>
                <filter
                  id="cta-spot-softer"
                  x="-22%"
                  y="-5%"
                  width="144%"
                  height="120%"
                  colorInterpolationFilters="sRGB"
                >
                  <feGaussianBlur in="SourceGraphic" stdDeviation="26" />
                </filter>
                <filter
                  id="cta-spot-glow"
                  x="-100%"
                  y="-100%"
                  width="300%"
                  height="300%"
                  colorInterpolationFilters="sRGB"
                >
                  <feGaussianBlur in="SourceGraphic" stdDeviation="8" />
                </filter>
              </defs>

              {/* Beam — appears after bulb */}
              <motion.g
                initial={reduced ? false : { opacity: 0, scaleY: 0.2 }}
                whileInView={
                  reduced
                    ? { opacity: 1, scaleY: 1 }
                    : { opacity: 1, scaleY: 1 }
                }
                viewport={{ once: true }}
                transition={{
                  delay: reduced ? 0 : APPEAR.cone.delay,
                  duration: reduced ? 0 : APPEAR.cone.duration,
                  ease: [0.22, 1, 0.36, 1],
                }}
                style={{ transformOrigin: "200px 118px" }}
              >
                <motion.polygon
                  points="186,118 214,118 395,630 5,630"
                  fill="url(#cta-spot-cone)"
                  filter="url(#cta-spot-softer)"
                  animate={
                    reduced
                      ? { opacity: 0.85 }
                      : { opacity: [0.72, 0.9, 0.72] }
                  }
                  transition={
                    reduced
                      ? undefined
                      : {
                          delay: APPEAR.cone.delay + APPEAR.cone.duration,
                          duration: 7,
                          repeat: Infinity,
                          ease: "easeInOut",
                        }
                  }
                />
                <polygon
                  points="190,120 210,120 360,630 40,630"
                  fill="url(#cta-spot-cone)"
                  filter="url(#cta-spot-soft)"
                  opacity="0.95"
                />
                <polygon
                  points="194,122 206,122 285,630 115,630"
                  fill="url(#cta-spot-core)"
                  filter="url(#cta-spot-soft)"
                  opacity="0.92"
                />
                <polygon
                  points="198,124 202,124 235,610 165,610"
                  fill="url(#cta-spot-ray)"
                  opacity="0.75"
                />
                <polygon
                  points="196,126 199,126 150,615 125,615"
                  fill="url(#cta-spot-ray)"
                  opacity="0.4"
                />
                <polygon
                  points="201,126 204,126 275,615 250,615"
                  fill="url(#cta-spot-ray)"
                  opacity="0.4"
                />
              </motion.g>

              {/* Fixture — cable + dome shade */}
              <motion.g
                initial={reduced ? false : { opacity: 0, y: -28 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true }}
                transition={{
                  delay: reduced ? 0 : APPEAR.fixture.delay,
                  duration: reduced ? 0 : APPEAR.fixture.duration,
                  ease: [0.22, 1, 0.36, 1],
                }}
              >
                <line
                  x1="200"
                  y1="0"
                  x2="200"
                  y2="48"
                  stroke="url(#cta-spot-cable)"
                  strokeWidth="1.5"
                />
                {/* Mount nub */}
                <circle cx="200" cy="48" r="3.5" fill="#1a1e1c" />

                {/* Dome exterior (half-sphere shell) */}
                <path
                  d="M146 88 A54 54 0 0 1 254 88 L248 96 Q200 108 152 96 Z"
                  fill="url(#cta-spot-dome-out)"
                />
                <path
                  d="M148 86 A52 52 0 0 1 252 86"
                  fill="none"
                  stroke="#0a0c0b"
                  strokeWidth="1"
                />

                {/* Warm gold interior visible under rim */}
                <ellipse
                  cx="200"
                  cy="90"
                  rx="48"
                  ry="14"
                  fill="url(#cta-spot-dome-in)"
                  opacity="0.95"
                />
                <ellipse
                  cx="200"
                  cy="92"
                  rx="44"
                  ry="10"
                  fill="#1a1208"
                  opacity="0.35"
                />

                {/* Rim ring */}
                <ellipse
                  cx="200"
                  cy="96"
                  rx="52"
                  ry="7"
                  fill="none"
                  stroke="#2a302c"
                  strokeWidth="1.5"
                />
                <ellipse
                  cx="200"
                  cy="95"
                  rx="50"
                  ry="5.5"
                  fill="#0c0f0d"
                  opacity="0.8"
                />
              </motion.g>

              {/* Bulb — lights up after fixture lands */}
              <motion.g
                initial={reduced ? false : { opacity: 0, scale: 0.4 }}
                whileInView={{ opacity: 1, scale: 1 }}
                viewport={{ once: true }}
                transition={{
                  delay: reduced ? 0 : APPEAR.bulb.delay,
                  duration: reduced ? 0 : APPEAR.bulb.duration,
                  ease: "easeOut",
                }}
                style={{ transformOrigin: "200px 112px" }}
              >
                <circle
                  cx="200"
                  cy="112"
                  r="22"
                  fill="url(#cta-spot-bulb)"
                  filter="url(#cta-spot-glow)"
                  opacity="0.9"
                />
                <ellipse
                  cx="200"
                  cy="108"
                  rx="7"
                  ry="9"
                  fill="#FFF4C8"
                  filter="url(#cta-spot-glow)"
                />
                <ellipse cx="200" cy="107" rx="3.5" ry="4.5" fill="#ffffff" />
              </motion.g>
            </svg>

            {/* Dust / bokeh — after cone */}
            <motion.div
              className="absolute inset-0 hidden sm:block"
              initial={reduced ? false : { opacity: 0 }}
              whileInView={{ opacity: 1 }}
              viewport={{ once: true }}
              transition={{
                delay: reduced ? 0 : APPEAR.dust.delay,
                duration: reduced ? 0 : APPEAR.dust.duration,
              }}
            >
              {DUST.map((d, i) => (
                <span
                  key={i}
                  className={cn(
                    "absolute rounded-full bg-[#E8CF79]",
                    !reduced && "cta-dust-float",
                  )}
                  style={{
                    left: d.left,
                    top: d.top,
                    width: d.size,
                    height: d.size,
                    opacity: d.opacity,
                    animationDelay: `${d.delay}s`,
                    boxShadow: `0 0 ${d.size * 2}px rgba(232, 207, 121, 0.5)`,
                  }}
                />
              ))}
            </motion.div>
          </div>
        </div>

        <div
          className="absolute inset-x-0 bottom-0 h-1/3"
          style={{
            background:
              "linear-gradient(to top, #060908 0%, #060908 40%, transparent 100%)",
          }}
        />
      </div>

      <div className="relative z-10 flex flex-1 flex-col items-center justify-end px-5 pb-20 pt-[min(42vh,22rem)] sm:justify-center sm:pb-28 sm:pt-[min(38vh,24rem)]">
        <motion.div
          className="flex w-full max-w-2xl flex-col items-center"
          initial={reduced ? false : { opacity: 0, y: 24 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={{ once: true }}
          transition={{
            delay: reduced ? 0 : APPEAR.content.delay,
            duration: reduced ? 0 : APPEAR.content.duration,
            ease: "easeOut",
          }}
        >
          {children}
        </motion.div>
      </div>
    </div>
  );
}

/** Timing for parent copy if needed; content already wrapped above. */
export const CTA_SPOTLIGHT_CONTENT_DELAY = APPEAR.content.delay;
