// Generates src/generated/types.ts from the server's OpenAPI spec
// (docs/swagger.json, Swagger 2.0 as emitted by swaggo). Types only —
// no runtime code; the hand-written client in src/client.ts stays the
// ergonomic surface and the generated types cover the long tail.
//
//   node scripts/gen-types.mjs           rewrite src/generated/types.ts
//   node scripts/gen-types.mjs --check   exit 1 when the committed file is stale
//
// Name mapping: definition keys are flattened Go package paths
// (github_com_wamux-dev_wamux_pkg_call_service.CallInfo). The wamux
// prefix is dropped, other hosts keep a PascalCase package prefix, and
// collisions get a numeric suffix in sorted-key order (deterministic).
import { readFileSync, writeFileSync, mkdirSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..', '..');
const specPath = join(root, 'docs', 'swagger.json');
const outPath = join(here, '..', 'src', 'generated', 'types.ts');

const spec = JSON.parse(readFileSync(specPath, 'utf8'));
const definitions = spec.definitions ?? {};

const pascal = (s) => (s ? s[0].toUpperCase() + s.slice(1) : s);

function baseTypeName(key) {
  const dot = key.lastIndexOf('.');
  let pkg = dot >= 0 ? key.slice(0, dot) : '';
  const type = dot >= 0 ? key.slice(dot + 1) : key;
  pkg = pkg
    .replace(/^github_com_wamux-dev_wamux_pkg_/, '')
    .replace(/^github_com_wamux-dev_wamux_/, '')
    .replace(/^github_com_polymorfa_hypermeow_/, 'hypermeow_')
    .replace(/^github_com_/, '');
  const parts = pkg.split(/[_-]+/).filter(Boolean).map(pascal);
  return [...parts, pascal(type)].join('');
}

const nameByKey = new Map();
{
  const used = new Map();
  for (const key of Object.keys(definitions).sort()) {
    let name = baseTypeName(key);
    if (used.has(name)) {
      let n = used.get(name) + 1;
      let candidate = `${name}${n}`;
      while (used.has(candidate)) {
        n += 1;
        candidate = `${name}${n}`;
      }
      used.set(name, n);
      used.set(candidate, 1);
      name = candidate;
    } else {
      used.set(name, 1);
    }
    nameByKey.set(key, name);
  }
}

const refName = (ref) => {
  const key = ref.replace(/^#\/definitions\//, '');
  return nameByKey.get(key) ?? 'unknown';
};

const literal = (v) => (typeof v === 'string' ? JSON.stringify(v) : String(v));

function resolve(schema, indent = '') {
  if (!schema || typeof schema !== 'object') return 'unknown';
  if (schema.$ref) return refName(schema.$ref);
  if (Array.isArray(schema.enum) && schema.enum.length > 0) {
    return schema.enum.map(literal).join(' | ');
  }
  if (Array.isArray(schema.allOf)) {
    return schema.allOf.map((s) => resolve(s, indent)).join(' & ');
  }
  switch (schema.type) {
    case 'integer':
    case 'number':
      return 'number';
    case 'boolean':
      return 'boolean';
    case 'string':
      return 'string';
    case 'array':
      return `Array<${resolve(schema.items ?? {}, indent)}>`;
    case 'object': {
      if (schema.properties && Object.keys(schema.properties).length > 0) {
        return inlineObject(schema, indent);
      }
      if (schema.additionalProperties && typeof schema.additionalProperties === 'object') {
        return `Record<string, ${resolve(schema.additionalProperties, indent)}>`;
      }
      return 'Record<string, unknown>';
    }
    default:
      return 'unknown';
  }
}

const ident = (name) => /^[A-Za-z_$][A-Za-z0-9_$]*$/.test(name) ? name : JSON.stringify(name);

function comment(text, indent = '') {
  const clean = String(text).replace(/\*\//g, '* /').replace(/\s+/g, ' ').trim().slice(0, 200);
  return clean ? `${indent}/** ${clean} */\n` : '';
}

function inlineObject(schema, indent) {
  const required = new Set(schema.required ?? []);
  const inner = indent + '  ';
  const lines = Object.entries(schema.properties).map(([prop, propSchema]) => {
    const optional = required.has(prop) ? '' : '?';
    const doc = propSchema.description ? comment(propSchema.description, inner) : '';
    return `${doc}${inner}${ident(prop)}${optional}: ${resolve(propSchema, inner)};`;
  });
  return `{\n${lines.join('\n')}\n${indent}}`;
}

function definitionType(key, schema) {
  const name = nameByKey.get(key);
  if (!schema || typeof schema !== 'object') return `export type ${name} = unknown;`;
  if (Array.isArray(schema.enum) && schema.enum.length > 0) {
    return `export type ${name} = ${schema.enum.map(literal).join(' | ')};`;
  }
  if (schema.$ref) return `export type ${name} = ${refName(schema.$ref)};`;
  if (Array.isArray(schema.allOf) && schema.allOf.length > 0) {
    const parts = schema.allOf.map((s) => resolve(s));
    if (schema.properties) parts.push(inlineObject(schema, ''));
    return `export type ${name} = ${parts.join(' & ')};`;
  }
  if (schema.type === 'object' || schema.properties) {
    if (schema.properties && Object.keys(schema.properties).length > 0) {
      const required = new Set(schema.required ?? []);
      const lines = Object.entries(schema.properties).map(([prop, propSchema]) => {
        const optional = required.has(prop) ? '' : '?';
        const doc = propSchema.description ? comment(propSchema.description, '  ') : '';
        return `${doc}  ${ident(prop)}${optional}: ${resolve(propSchema, '  ')};`;
      });
      const doc = schema.description ? comment(schema.description) : '';
      return `${doc}export interface ${name} {\n${lines.join('\n')}\n}`;
    }
    if (schema.additionalProperties && typeof schema.additionalProperties === 'object') {
      return `export type ${name} = Record<string, ${resolve(schema.additionalProperties)}>;`;
    }
    return `export type ${name} = Record<string, unknown>;`;
  }
  return `export type ${name} = ${resolve(schema)};`;
}

const header = `// GENERATED from docs/swagger.json by scripts/gen-types.mjs — do not edit by hand.
// Regenerate with: npm run gen:types   (fails CI freshness when stale: npm run check:types)

`;

const body = Object.keys(definitions)
  .sort()
  .map((key) => definitionType(key, definitions[key]))
  .join('\n\n');

const output = `${header}${body}\n`;

if (process.argv.includes('--check')) {
  const current = existsSync(outPath) ? readFileSync(outPath, 'utf8') : '';
  if (current !== output) {
    console.error(
      `src/generated/types.ts is stale (docs/swagger.json has ${Object.keys(definitions).length} definitions). ` +
        'Run: npm run gen:types'
    );
    process.exit(1);
  }
  console.log(`types up to date (${Object.keys(definitions).length} definitions)`);
} else {
  mkdirSync(dirname(outPath), { recursive: true });
  writeFileSync(outPath, output);
  console.log(`wrote ${outPath} (${Object.keys(definitions).length} definitions)`);
}
