import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

const STEPS = [
  { n: 1, label: "onboarding.steps.identity" },
  { n: 2, label: "onboarding.steps.interests" },
  { n: 3, label: "onboarding.steps.space" },
] as const;

export function OnboardingProgress({ current }: { current: 1 | 2 | 3 }) {
  const t = useT();
  return (
    <nav aria-label={t("onboarding.progress")} className="w-full">
      <ol className="flex items-center gap-2 sm:gap-3">
        {STEPS.map((step, i) => {
          const active = step.n === current;
          const done = step.n < current;
          return (
            <li key={step.n} className="flex flex-1 items-center gap-2 sm:gap-3">
              <div className="flex items-center gap-2">
                <span
                  className={cn(
                    "flex size-7 items-center justify-center rounded-full border text-xs font-medium sm:size-8",
                    active &&
                      "border-glitch-accent bg-glitch-accent/15 text-glitch-accent",
                    done &&
                      "border-glitch-accent/50 bg-glitch-accent/10 text-glitch-accent",
                    !active &&
                      !done &&
                      "border-glitch-border text-glitch-muted",
                  )}
                  aria-current={active ? "step" : undefined}
                >
                  {step.n}
                </span>
                <span
                  className={cn(
                    "hidden text-xs sm:inline md:text-sm",
                    active ? "text-glitch-text" : "text-glitch-muted",
                  )}
                >
                  {t(step.label)}
                </span>
              </div>
              {i < STEPS.length - 1 && (
                <div
                  className={cn(
                    "h-px flex-1",
                    done ? "bg-glitch-accent/40" : "bg-glitch-border",
                  )}
                  aria-hidden
                />
              )}
            </li>
          );
        })}
      </ol>
      <p className="mt-2 text-xs text-glitch-muted sm:hidden">
        {t("onboarding.stepOf", { current, label: t(STEPS[current - 1].label) })}
      </p>
    </nav>
  );
}
