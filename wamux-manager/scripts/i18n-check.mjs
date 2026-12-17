#!/usr/bin/env bun
// i18n parity gate: loads the shell translations and every namespace module,
// then reports missing keys, placeholder mismatches and empty values across all
// supported languages. Run with `bun run i18n:check`.
import { readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const nsDir = join(root, 'src/i18n/namespaces');

const { translations, LANGUAGES } = await import(
  pathToFileURL(join(root, 'src/i18n/translations.ts')).href
);

for (const file of readdirSync(nsDir).sort()) {
  if (!file.endsWith('.ts')) continue;
  // Each module merges its strings into the live dictionaries on import.
  await import(pathToFileURL(join(nsDir, file)).href);
}

const langs = LANGUAGES.map((l) => l.id);
const pt = translations.pt;
const problems = [];

const placeholders = (value) =>
  [...value.matchAll(/\{(\w+)\}/g)]
    .map((m) => m[1])
    .sort()
    .join(',');

for (const lang of langs) {
  if (lang === 'pt') continue;
  const dict = translations[lang] ?? {};
  for (const key of Object.keys(pt)) {
    const value = dict[key];
    if (value === undefined) {
      problems.push(`missing key [${lang}]: ${key}`);
      continue;
    }
    if (typeof value !== 'string' || value.trim() === '') {
      problems.push(`empty value [${lang}]: ${key}`);
      continue;
    }
    if (placeholders(value) !== placeholders(pt[key] ?? '')) {
      problems.push(`placeholder mismatch [${lang}]: ${key}`);
    }
  }
  for (const key of Object.keys(dict)) {
    if (!(key in pt)) problems.push(`extra key [${lang}]: ${key}`);
  }
}

for (const lang of langs) {
  for (const [key, value] of Object.entries(translations[lang] ?? {})) {
    if (typeof value !== 'string' || value.trim() === '') {
      problems.push(`empty value [${lang}]: ${key}`);
    }
  }
}

for (const lang of langs) {
  console.log(
    `${lang}: ${Object.keys(translations[lang] ?? {}).length} keys`
  );
}

if (problems.length > 0) {
  console.error(`\n${problems.length} problem(s):`);
  for (const p of problems.slice(0, 100)) console.error(`  - ${p}`);
  if (problems.length > 100) console.error(`  ... and ${problems.length - 100} more`);
  process.exit(1);
}

console.log(`\nOK: all ${langs.length} languages are in parity (${Object.keys(pt).length} keys).`);
