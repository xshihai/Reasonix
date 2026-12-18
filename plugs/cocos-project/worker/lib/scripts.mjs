import fs from 'node:fs';
import path from 'node:path';
import { compressUuid } from './uuid.mjs';

const SKIP_DIRS = new Set(['node_modules', '.git', 'library', 'temp', 'build', 'dist', 'output']);

function walk(dir, acc) {
  let entries;
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true });
  } catch {
    return acc;
  }
  for (const entry of entries) {
    if (entry.isDirectory()) {
      if (!SKIP_DIRS.has(entry.name)) walk(path.join(dir, entry.name), acc);
    } else if (entry.name.endsWith('.ts') || entry.name.endsWith('.js')) {
      if (!entry.name.endsWith('.d.ts')) acc.push(path.join(dir, entry.name));
    }
  }
  return acc;
}

function ccClassName(text) {
  const match = text.match(/@ccclass\s*\(\s*(['"])(.*?)\1\s*\)/);
  if (match) return match[2];
  const legacy = text.match(/ccclass\s*\(\s*(['"])(.*?)\1\s*\)/);
  if (legacy) return legacy[2];
  const cls = text.match(/(?:export\s+)?(?:default\s+)?class\s+([A-Za-z_$][\w$]*)/);
  return cls ? cls[1] : null;
}

/**
 * Maps component CIDs to the script asset that declares them. Cocos writes a script
 * component's `__type__` as the script uuid compressed with `head=5` (23 chars).
 */
export function buildScriptIndex(projectRoot) {
  const assets = path.join(projectRoot, 'assets');
  const entries = [];
  for (const file of walk(assets, [])) {
    const metaFile = `${file}.meta`;
    if (!fs.existsSync(metaFile)) continue;
    let meta;
    try {
      meta = JSON.parse(fs.readFileSync(metaFile, 'utf8'));
    } catch {
      continue;
    }
    if (!meta?.uuid) continue;
    let text = '';
    try {
      text = fs.readFileSync(file, 'utf8');
    } catch {
      continue;
    }
    const className = ccClassName(text) || path.basename(file, path.extname(file));
    const cids = [...new Set([compressUuid(meta.uuid, false), compressUuid(meta.uuid, true)])];
    entries.push({
      path: path.resolve(file),
      relative: path.relative(projectRoot, file),
      uuid: meta.uuid,
      className,
      cids,
    });
  }
  const byCid = new Map();
  const byClass = new Map();
  const byPath = new Map();
  for (const entry of entries) {
    for (const cid of entry.cids) byCid.set(cid, entry);
    byClass.set(entry.className, entry);
    byPath.set(entry.path, entry);
    byPath.set(entry.relative, entry);
    byPath.set(entry.relative.replaceAll('\\', '/'), entry);
  }
  return { projectRoot, entries, byCid, byClass, byPath };
}

export function resolveScriptRef(index, ref) {
  const value = String(ref ?? '').trim();
  if (!value) return null;
  if (value.startsWith('cc.')) return { type: value, builtin: true };
  const normalized = value.replaceAll('\\', '/');
  if (index.byPath.has(value)) return index.byPath.get(value);
  if (index.byPath.has(normalized)) return index.byPath.get(normalized);
  const fromRoot = path.resolve(index.projectRoot ?? '.', value);
  if (index.byPath.has(fromRoot)) return index.byPath.get(fromRoot);
  const asPath = path.resolve(value);
  if (index.byPath.has(asPath)) return index.byPath.get(asPath);
  if (index.byClass.has(value)) return index.byClass.get(value);
  if (index.byCid.has(value)) return index.byCid.get(value);
  if (index.byPath.has(`${value}.ts`)) return index.byPath.get(`${value}.ts`);
  if (index.byPath.has(`${value}.js`)) return index.byPath.get(`${value}.js`);
  return null;
}

export function matchComponentType(comp, ref, index) {
  const type = String(comp?.__type__ ?? '');
  const value = String(ref ?? '').trim();
  if (!value) return false;
  if (type === value) return true;
  const entry = resolveScriptRef(index, value);
  if (entry?.type === value) return type === value;
  if (entry?.cids?.includes(type)) return true;
  if (entry?.className === type) return true;
  return value.length >= 3 && type.includes(value);
}

export function describeType(index, type) {
  const entry = index?.byCid?.get(type);
  if (!entry) return null;
  return { className: entry.className, script: entry.relative, uuid: entry.uuid };
}

/** Resolves a user-supplied component reference to the CID stored in the document. */
export function componentTypeRef(index, ref) {
  const value = String(ref ?? '').trim();
  const entry = resolveScriptRef(index, value);
  if (entry?.cids?.length) return entry.cids[0];
  return value;
}
