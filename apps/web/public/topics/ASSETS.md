# Topic photos

Local WebP assets for the Interest Archive polaroid picker (and home feed covers).

- Path: `/topics/{key}.webp` (served from `public/topics/`)
- License: [Unsplash License](https://unsplash.com/license)
- Photo IDs are recorded as `unsplashId` in `src/data/onboarding/topics.ts`

Kept outside `/onboarding/*` so NextAuth middleware does not intercept image requests.
