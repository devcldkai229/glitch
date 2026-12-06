"use client";

import { motion, useReducedMotion } from "motion/react";

import { ProductPreview } from "@/components/landing/product-preview";
import { useT } from "@/i18n/provider";

export function ProductExperienceSection() {
  const t = useT();
  const reduced = useReducedMotion();

  return (
    <section
      id="product"
      className="relative scroll-mt-20 border-t border-glitch-border/60 bg-glitch-bg py-24 sm:py-32"
      aria-labelledby="product-heading"
    >
      <div className="mx-auto max-w-6xl px-4 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <h2
            id="product-heading"
            className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-4xl md:text-5xl"
          >
            {t("landing.experience.title")}
          </h2>
          <p className="mt-5 text-base leading-relaxed text-glitch-muted sm:text-lg">
            {t("landing.experience.body")}
          </p>
        </div>

        <motion.div
          initial={reduced ? false : { opacity: 0, y: 24 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={{ once: true, margin: "-80px" }}
          transition={{ duration: 0.55 }}
          className="mt-14"
        >
          <ProductPreview />
        </motion.div>
      </div>
    </section>
  );
}
