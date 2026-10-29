const capabilities = [
  {
    title: "Search with context",
    body: "Find relevant discussions and information without losing the surrounding conversation.",
    status: "In development",
  },
  {
    title: "Moderation assistance",
    body: "Give community teams better tools to review and respond to harmful activity.",
    status: "Planned",
  },
  {
    title: "Live moments",
    body: "Bring broadcasts and shared live experiences into community spaces.",
    status: "Planned",
  },
];

export function FutureCapabilitiesSection() {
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
            A little more signal. A lot less noise.
          </h2>
          <p className="mt-5 text-base leading-relaxed text-glitch-muted sm:text-lg">
            As communities grow, better tools can help people find context, keep
            conversations healthy, and make more of the moments that matter.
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
                  {item.title}
                </h3>
                <p className="mt-3 max-w-xl text-sm leading-relaxed text-glitch-muted sm:text-base">
                  {item.body}
                </p>
              </div>
              <p className="justify-self-start rounded-md border border-glitch-border px-2.5 py-1 text-xs text-glitch-muted md:justify-self-end">
                {item.status}
              </p>
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
