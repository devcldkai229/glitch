"use client";

/**
 * Decorative profile cover — illustrative only.
 * Identity has no user banner field; do not imply cover is saved to the account.
 */
export function ProfileCover() {
  return (
    <div
      className="profile-cover relative h-36 overflow-hidden sm:h-44 md:h-52"
      aria-hidden
    >
      <div className="absolute inset-0 bg-glitch-bg" />
      <div
        className="absolute inset-0 opacity-90"
        style={{
          backgroundImage: `
            radial-gradient(ellipse 80% 60% at 12% 20%, rgba(126, 182, 255, 0.18), transparent 55%),
            radial-gradient(ellipse 50% 40% at 88% 70%, rgba(242, 240, 235, 0.06), transparent 50%),
            linear-gradient(135deg, #12161e 0%, #0b0d10 45%, #151a24 100%)
          `,
        }}
      />
      <svg
        className="absolute inset-0 size-full opacity-[0.35]"
        xmlns="http://www.w3.org/2000/svg"
        preserveAspectRatio="none"
      >
        <defs>
          <pattern
            id="profile-grid"
            width="48"
            height="48"
            patternUnits="userSpaceOnUse"
          >
            <path
              d="M48 0H0V48"
              fill="none"
              stroke="rgba(126,182,255,0.12)"
              strokeWidth="1"
            />
          </pattern>
        </defs>
        <rect width="100%" height="100%" fill="url(#profile-grid)" />
        <path
          d="M0 120 Q 200 40 400 100 T 800 80"
          fill="none"
          stroke="rgba(126,182,255,0.25)"
          strokeWidth="1.25"
        />
        <path
          d="M0 160 Q 240 90 480 140 T 960 110"
          fill="none"
          stroke="rgba(242,240,235,0.08)"
          strokeWidth="1"
        />
      </svg>
      <p className="absolute bottom-2 right-3 text-[10px] text-glitch-muted/70">
        Decorative cover · not saved to your account
      </p>
    </div>
  );
}
