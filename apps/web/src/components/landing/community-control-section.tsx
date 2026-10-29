"use client";

import { permissionsPreview } from "@/data/landing/global-connections";
import { cn } from "@/lib/utils";

export function CommunityControlSection() {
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
            Your space. Your rules.
          </h2>
          <p className="mt-5 max-w-md text-base leading-relaxed text-glitch-muted sm:text-lg">
            Set the tone, define access, and give every conversation the right
            level of visibility.
          </p>

          <dl className="mt-10 space-y-6">
            <div>
              <dt className="font-display text-lg font-semibold text-glitch-text">
                Roles that make sense
              </dt>
              <dd className="mt-1 text-sm leading-relaxed text-glitch-muted">
                Give members the right responsibilities without handing over
                unnecessary access.
              </dd>
            </div>
            <div>
              <dt className="font-display text-lg font-semibold text-glitch-text">
                Channels with boundaries
              </dt>
              <dd className="mt-1 text-sm leading-relaxed text-glitch-muted">
                Organize public and private conversations with clear visibility
                rules.
              </dd>
            </div>
            <div>
              <dt className="font-display text-lg font-semibold text-glitch-text">
                Tools for healthier spaces
              </dt>
              <dd className="mt-1 text-sm leading-relaxed text-glitch-muted">
                Build the foundation for moderation and community safety —
                without claiming AI solves abuse on its own.
              </dd>
            </div>
          </dl>
        </div>

        <div
          className="rounded-xl border border-glitch-border bg-glitch-surface p-5 shadow-[0_24px_80px_-40px_rgba(0,0,0,0.7)]"
          aria-label="Illustrative community settings preview"
        >
          <p className="mb-4 text-xs tracking-wide text-glitch-muted uppercase">
            Settings preview
          </p>

          <div className="space-y-5">
            <div>
              <h3 className="mb-2 text-sm font-medium text-glitch-text">Roles</h3>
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
                      {role.name}
                    </span>
                    <span className="text-xs text-glitch-muted">
                      {role.access}
                    </span>
                  </li>
                ))}
              </ul>
            </div>

            <div>
              <h3 className="mb-2 text-sm font-medium text-glitch-text">
                Channel visibility
              </h3>
              <ul className="space-y-2">
                {permissionsPreview.channels.map((ch) => (
                  <li
                    key={ch.name}
                    className="flex items-center justify-between rounded-lg border border-glitch-border bg-[#10141a] px-3 py-2 text-sm"
                  >
                    <span className="text-glitch-text">{ch.name}</span>
                    <span className="rounded-md bg-white/5 px-2 py-0.5 text-xs text-glitch-muted">
                      {ch.visibility}
                    </span>
                  </li>
                ))}
              </ul>
            </div>

            <div>
              <h3 className="mb-2 text-sm font-medium text-glitch-text">
                Moderator · permissions
              </h3>
              <ul className="space-y-2">
                {permissionsPreview.toggles.map((toggle) => (
                  <li
                    key={toggle.label}
                    className="flex items-center justify-between rounded-lg border border-glitch-border px-3 py-2 text-sm"
                  >
                    <span className="text-glitch-muted">{toggle.label}</span>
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
                      {toggle.label}: {toggle.enabled ? "on" : "off"}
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
