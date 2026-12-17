import { translations, type Lang } from './translations';

export type Vars = Record<string, string | number>;

export const LANG_STORAGE_KEY = 'wamux-lang';

const SUPPORTED_LANGS: Lang[] = ['pt', 'en', 'es', 'fr'];

function asLang(value: string | null): Lang | null {
  return value && (SUPPORTED_LANGS as string[]).includes(value) ? (value as Lang) : null;
}

export function detectLang(): Lang {
  if (typeof window === 'undefined') return 'pt';
  const saved = asLang(localStorage.getItem(LANG_STORAGE_KEY));
  if (saved) return saved;
  const browser = navigator.language?.toLowerCase() ?? '';
  if (browser.startsWith('en')) return 'en';
  if (browser.startsWith('es')) return 'es';
  if (browser.startsWith('fr')) return 'fr';
  return 'pt';
}

export const localeOf = (lang: Lang): string =>
  lang === 'pt' ? 'pt-BR' : lang === 'en' ? 'en-US' : lang === 'es' ? 'es-ES' : 'fr-FR';

export function translateTo(lang: Lang, key: string, vars?: Vars): string {
  const raw = translations[lang][key] ?? translations.pt[key] ?? key;
  if (!vars) return raw;
  return raw.replace(/\{(\w+)\}/g, (_, name: string) => String(vars[name] ?? `{${name}}`));
}

/** For code outside React, such as the API client. */
export const translate = (key: string, vars?: Vars): string =>
  translateTo(detectLang(), key, vars);
