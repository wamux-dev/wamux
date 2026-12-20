import { describe, expect, it } from 'vitest';

import { LANGUAGES, translations, type Lang } from './translations';

const ALL_LANGS: Lang[] = ['pt', 'en', 'es', 'fr'];

type Dict = Record<string, string>;

const nsModules = import.meta.glob<{ [name: string]: unknown }>('./namespaces/*.ts', {
  eager: true,
});

/** namespace file name (e.g. "dashboard") → the keys it defines, per language. */
const namespaceDicts = new Map<string, Record<string, Dict>>();
const namespaceKeys = new Map<string, Set<string>>();
for (const [file, mod] of Object.entries(nsModules)) {
  const ns = Object.values(mod)[0] as Record<string, Dict>;
  const name = file.replace(/^.*\/|\.ts$/g, '');
  namespaceDicts.set(name, ns);
  namespaceKeys.set(name, new Set(Object.keys(ns.pt ?? {})));
}

// Every app source file as text, read through Vite rather than node:fs so the
// test typechecks with the app's (browser-only) tsconfig.
const sources = Object.entries(
  import.meta.glob<string>(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}', '!../i18n/**'], {
    query: '?raw',
    import: 'default',
    eager: true,
  })
);

// A literal key in quotes, or the static prefix of a template key like `ns.x.${y}`.
const KEY = /['"`]([a-zA-Z]+\.[a-zA-Z0-9_.]+?)(?:['"`]|\.?\$\{)/g;

const placeholders = (value: string) =>
  [...value.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();

describe('i18n namespaces', () => {
  it('declares a dictionary for every supported language', () => {
    expect(LANGUAGES.map((l) => l.id)).toEqual(ALL_LANGS);
  });

  it('has every key in all languages', () => {
    for (const lang of ALL_LANGS) {
      if (lang === 'pt') continue;
      const missing = Object.keys(translations.pt).filter((key) => !(key in translations[lang]));
      expect(missing, `missing keys in ${lang}`).toEqual([]);
      const extra = Object.keys(translations[lang]).filter((key) => !(key in translations.pt));
      expect(extra, `extra keys in ${lang}`).toEqual([]);
    }
  });

  it('has every namespace key in every language', () => {
    const problems: string[] = [];
    for (const [ns, dict] of namespaceDicts) {
      const ptKeys = Object.keys(dict.pt ?? {});
      for (const lang of ALL_LANGS) {
        const keys = new Set(Object.keys(dict[lang] ?? {}));
        const missing = ptKeys.filter((key) => !keys.has(key));
        if (missing.length > 0) {
          problems.push(`${ns}/${lang} missing ${missing.length}: ${missing.slice(0, 3).join(', ')}`);
        }
        const extra = [...keys].filter((key) => !(key in (dict.pt ?? {})));
        if (extra.length > 0) {
          problems.push(`${ns}/${lang} has ${extra.length} extra: ${extra.slice(0, 3).join(', ')}`);
        }
      }
    }
    expect(problems).toEqual([]);
  });

  it('keeps {placeholders} identical across languages', () => {
    const problems: string[] = [];
    for (const key of Object.keys(translations.pt)) {
      const expected = placeholders(translations.pt[key]).join(',');
      for (const lang of ALL_LANGS) {
        if (lang === 'pt') continue;
        const got = placeholders(translations[lang][key] ?? '').join(',');
        if (got !== expected) {
          problems.push(`${key} [${lang}]: pt={${expected}} ${lang}={${got}}`);
        }
      }
    }
    expect(problems).toEqual([]);
  });

  it('has no empty translation values', () => {
    const empty: string[] = [];
    for (const lang of ALL_LANGS) {
      for (const [key, value] of Object.entries(translations[lang])) {
        if (typeof value !== 'string' || value.trim() === '') {
          empty.push(`${lang}:${key}`);
        }
      }
    }
    expect(empty).toEqual([]);
  });

  it('is imported by every file that uses its keys', () => {
    const problems: string[] = [];

    for (const [file, code] of sources) {
      for (const [ns, keys] of namespaceKeys) {
        const uses = [...code.matchAll(KEY)].some(([, key]) =>
          keys.has(key) || [...keys].some((k) => k.startsWith(key + '.'))
        );
        // A real side-effect import at the start of a line, not a mention in a comment.
        const imports = new RegExp(`^import '@/i18n/namespaces/${ns}';`, 'm').test(code);
        if (uses && !imports) {
          problems.push(`${file.replaceAll('../', '')} uses ${ns}.* without importing '@/i18n/namespaces/${ns}'`);
        }
      }
    }

    expect(problems).toEqual([]);
  });
});
