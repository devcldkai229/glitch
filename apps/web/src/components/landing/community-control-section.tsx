"use client";

import { permissionsPreview } from "@/data/landing/global-connections";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

export function CommunityControlSection() {
  const t = useT();
  return (
    <section
      id="community"
      className="relative scroll-mt-20 border-t border-glitch-border/60 py-24 sm:py-32"
      aria-labelledby="community-heading"
    >
      <div className="mx-auto grid max-w-6xl gap-14 px-4 lg:grid-cols-2 lg:items-center sm:px-6 lg:px-8">
        <div>
          <h2
            id="community-heading"
            className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-4xl md:text-5xl"
          >
            {t("landing.control.title")}
          </h2>
          <p className="mt-5 max-w-md text-base leading-relaxed text-glitch-muted sm:text-lg">
            {t("landing.control.body")}
          </p>

          <dl className="mt-10 space-y-6">
            <div>
              <dt className="font-display text-lg font-semibold text-glitch-text">
                {t("landing.control.rolesTitle")}
              </dt>
              <dd className="mt-1 text-sm leading-relaxed text-glitch-muted">
                {t("landing.control.rolesBody")}
              </dd>
            </div>
            <div>
              <dt className="font-display text-lg font-semibold text-glitch-text">
                {t("landing.control.channelsTitle")}
              </dt>
              <dd className="mt-1 text-sm leading-relaxed text-glitch-muted">
                {t("landing.control.channelsBody")}
              </dd>
            </div>
            <div>
              <dt className="font-display text-lg font-semibold text-glitch-text">
                {t("landing.control.toolsTitle")}
              </dt>
              <dd className="mt-1 text-sm leading-relaxed text-glitch-muted">
                {t("landing.control.toolsBody")}
              </dd>
            </div>
          </dl>
        </div>

        <div
          className="rounded-xl border border-glitch-border bg-glitch-surface p-5 shadow-[0_24px_80px_-40px_rgba(0,0,0,0.7)]"
          aria-label={t("landing.control.illustration")}
        >
          <p className="mb-4 text-xs tracking-wide text-glitch-muted uppercase">
            {t("landing.control.settingsPreview")}
          </p>

          <div className="space-y-5">
            <div>
              <h3 className="mb-2 text-sm font-medium text-glitch-text">{t("landing.control.roles")}</h3>
              <ul className="space-y-2">
                {permissionsPreview.roles.map((role) => (
                  <li
                    key={role.name}
                    className={cn(
                      "flex items-center justify-between rounded-lg border px-3 py-2 text-sm",
                      role.active
                        ? "border-glitch-accent/40 bg-glitch-accent/10"
                        : "border-glitch-border bg-[#10141a]",
                    )}
                  >
                    <span className="font-medium text-glitch-text">
                      {t(`landingDemo.roles.${role.name}`)}
                    </span>
                    <span className="text-xs text-glitch-muted">
                      {t(`landingDemo.access.${role.access}`)}
                    </span>
                  </li>
                ))}
              </ul>
            </div>

            <div>
              <h3 className="mb-2 text-sm font-medium text-glitch-text">
                {t("landing.control.channelVisibility")}
              </h3>
              <ul className="space-y-2">
                {permissionsPreview.channels.map((ch) => (
                  <li
                    key={ch.name}
                    className="flex items-center justify-between rounded-lg border border-glitch-border bg-[#10141a] px-3 py-2 text-sm"
                  >
                    <span className="text-glitch-text">{ch.name}</span>
                    <span className="rounded-md bg-white/5 px-2 py-0.5 text-xs text-glitch-muted">
                      {t(`landingDemo.visibility.${ch.visibility}`)}
                    </span>
                  </li>
                ))}
              </ul>
            </div>

            <div>
              <h3 className="mb-2 text-sm font-medium text-glitch-text">
                {t("landing.control.moderatorPerms")}
              </h3>
              <ul className="space-y-2">
                {permissionsPreview.toggles.map((toggle) => (
                  <li
                    key={toggle.label}
                    className="flex items-center justify-between rounded-lg border border-glitch-border px-3 py-2 text-sm"
                  >
                    <span className="text-glitch-muted">{t(`landingDemo.toggles.${toggle.label}`)}</span>
                    <span
                      className={cn(
                        "relative h-5 w-9 rounded-full transition-colors",
                        toggle.enabled ? "bg-glitch-accent" : "bg-[#2a303c]",
                      )}
                      aria-hidden
                    >
                      <span
                        className={cn(
                          "absolute top-0.5 size-4 rounded-full bg-white transition-transform",
                          toggle.enabled ? "left-4" : "left-0.5",
                        )}
                      />
                    </span>
                    <span className="sr-only">
                      {t(`landingDemo.toggles.${toggle.label}`)}: {toggle.enabled ? t("landingDemo.on") : t("landingDemo.off")}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
