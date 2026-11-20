/** Choices offered by the profile editor and privacy settings. */

export const PROFILE_LOCALES = [
  { value: "en", label: "English" },
  { value: "vi", label: "Tiếng Việt" },
] as const;

export const PROFILE_TIMEZONES = [
  "Asia/Ho_Chi_Minh",
  "Asia/Bangkok",
  "Asia/Singapore",
  "Asia/Tokyo",
  "Europe/London",
  "Europe/Paris",
  "America/New_York",
  "America/Los_Angeles",
  "UTC",
] as const;

/** i18n keys for safety_filter_level 0..3. */
export const SAFETY_FILTER_KEYS: Record<0 | 1 | 2 | 3, string> = {
  0: "profileSettings.safety.0",
  1: "profileSettings.safety.1",
  2: "profileSettings.safety.2",
  3: "profileSettings.safety.3",
};
