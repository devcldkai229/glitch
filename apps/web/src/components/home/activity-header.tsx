"use client";

export function ActivityHeader({ displayName }: { displayName: string }) {
  return (
    <header className="mb-5">
      <p className="text-[0.7rem] tracking-[0.14em] text-glitch-muted">
        YOUR COMMUNITIES, IN MOTION
      </p>
      <h1 className="mt-1.5 font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-[1.85rem]">
        See what&apos;s happening.
      </h1>
      <p className="mt-1.5 max-w-xl text-sm text-glitch-muted">
        The conversations, ideas, and moments worth catching up on
        {displayName ? (
          <>
            {" "}
            — welcome back,{" "}
            <span className="text-glitch-text/90">{displayName.split(" ")[0]}</span>
          </>
        ) : null}
        .
      </p>
    </header>
  );
}
