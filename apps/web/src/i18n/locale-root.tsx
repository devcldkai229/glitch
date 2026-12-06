import { getLocale, dictionaryFor } from "./server";
import { I18nProvider } from "./provider";

/**
 * Reads the request locale (cookie / Accept-Language) and provides its
 * dictionary. Rendered inside <Suspense> in the root layout: with Cache
 * Components the request-time cookie read must sit under a boundary.
 */
export async function LocaleRoot({ children }: { children: React.ReactNode }) {
  const locale = await getLocale();
  return (
    <I18nProvider locale={locale} messages={dictionaryFor(locale)}>
      {children}
    </I18nProvider>
  );
}
