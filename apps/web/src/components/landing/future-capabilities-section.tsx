import { getT } from "@/i18n/server";

const capabilities = [
  {
    title: "landing.next.searchTitle",
    body: "landing.next.searchBody",
    status: "landing.next.inDevelopment",
  },
  {
    title: "landing.next.modTitle",
    body: "landing.next.modBody",
    status: "landing.next.planned",
  },
  {
    title: "landing.next.liveTitle",
    body: "landing.next.liveBody",
    status: "landing.next.planned",
  },
];

export async function FutureCapabilitiesSection() {
  const t = await getT();
  return (
    <section
      id="next"
      className="relative scroll-mt-20 border-t border-glitch-border/60 py-24 sm:py-32"
      aria-labelledby="next-heading"
    >
      <div className="mx-auto max-w-6xl px-4 sm:px-6 lg:px-8">
        <div className="max-w-2xl">
          <h2
            id="next-heading"
            className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-4xl md:text-5xl"
          >
            {t("landing.next.title")}
          </h2>
          <p className="mt-5 text-base leading-relaxed text-glitch-muted sm:text-lg">
            {t("landing.next.body")}
          </p>
        </div>

        <div className="mt-16 space-y-0 border-t border-glitch-border">
          {capabilities.map((item, index) => (
            <article
              key={item.title}
              className="grid gap-4 border-b border-glitch-border py-10 md:grid-cols-[140px_1fr_200px] md:items-start md:gap-8"
            >
              <p className="font-mono text-xs tracking-[0.16em] text-glitch-muted">
                0{index + 1}
              </p>
              <div>
                <h3 className="font-display text-2xl font-semibold text-glitch-text">
                  {t(item.title)}
                </h3>
                <p className="mt-3 max-w-xl text-sm leading-relaxed text-glitch-muted sm:text-base">
                  {t(item.body)}
                </p>
              </div>
              <p className="justify-self-start rounded-md border border-glitch-border px-2.5 py-1 text-xs text-glitch-muted md:justify-self-end">
                {t(item.status)}
              </p>
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
