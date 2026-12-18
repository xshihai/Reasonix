import fs from 'node:fs';
import path from 'node:path';
import { compressUuid } from './uuid.mjs';
import { buildIndex } from './doc.mjs';
import { pathOf } from './node.mjs';
import { sha1, serializeLike, writeTextSafe } from './io.mjs';

const SKIP_DIRS = new Set(['node_modules', '.git', 'library', 'temp', 'build', 'dist', 'output']);

function walkMetas(dir, acc) {
  let entries;
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true });
  } catch {
    return acc;
  }
  for (const entry of entries) {
    if (entry.isDirectory()) {
      if (!SKIP_DIRS.has(entry.name)) walkMetas(path.join(dir, entry.name), acc);
    } else if (entry.name.endsWith('.meta')) {
      acc.push(path.join(dir, entry.name));
    }
  }
  return acc;
}

function walkDocs(dir, acc) {
  let entries;
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true });
  } catch {
    return acc;
  }
  for (const entry of entries) {
    if (entry.isDirectory()) {
      if (!SKIP_DIRS.has(entry.name)) walkDocs(path.join(dir, entry.name), acc);
    } else if (entry.name.endsWith('.scene') || entry.name.endsWith('.prefab')) {
      acc.push(path.join(dir, entry.name));
    }
  }
  return acc;
}

function addEntry(index, entry) {
  index.byUuid.set(entry.uuid, entry);
  if (!entry.subId) {
    index.byPath.set(path.resolve(entry.path), entry);
    index.byCompressed.set(compressUuid(entry.mainUuid, true), entry);
    index.byCompressed.set(compressUuid(entry.mainUuid, false), entry);
  } else {
    index.byPath.set(`${path.resolve(entry.assetPath)}@${entry.subId}`, entry);
  }
}

function collect(meta, assetPath, prefix, mainUuid, index) {
  const uuid = meta?.uuid;
  if (!uuid) return;
  if (!prefix) {
    const entry = {
      uuid,
      mainUuid: uuid,
      subId: null,
      path: assetPath,
      assetPath,
      importer: meta.importer,
      userData: meta.userData ?? {},
    };
    addEntry(index, entry);
  } else {
    const key = `${mainUuid}@${prefix}`;
    const entry = {
      uuid: key,
      mainUuid,
      subId: prefix,
      path: `${assetPath}@${prefix}`,
      assetPath,
      importer: meta.importer,
      displayName: meta.displayName,
      userData: meta.userData ?? {},
    };
    addEntry(index, entry);
    if (uuid.includes('@')) index.byUuid.set(uuid, entry);
  }
  for (const [subId, sub] of Object.entries(meta?.subMetas ?? {})) {
    collect(sub, assetPath, prefix ? `${prefix}/${subId}` : subId, mainUuid, index);
  }
}

export function buildAssetIndex(projectRoot) {
  const assets = path.join(projectRoot, 'assets');
  const index = { projectRoot, byUuid: new Map(), byPath: new Map(), byCompressed: new Map() };
  for (const metaFile of walkMetas(assets, [])) {
    let meta;
    try {
      meta = JSON.parse(fs.readFileSync(metaFile, 'utf8'));
    } catch {
      continue;
    }
    const assetPath = metaFile.slice(0, -'.meta'.length);
    collect(meta, assetPath, '', meta.uuid, index);
  }
  return index;
}

export function resolveAssetRef(index, ref) {
  const value = String(ref ?? '').trim();
  if (!value) return null;
  const direct = index.byUuid.get(value) ?? index.byCompressed.get(value);
  if (direct) return direct;
  if (index.byPath.has(value)) return index.byPath.get(value);
  const normalized = value.replaceAll('\\', '/');
  const fromRoot = path.resolve(index.projectRoot ?? '.', normalized);
  if (index.byPath.has(fromRoot)) return index.byPath.get(fromRoot);
  const asPath = path.resolve(value);
  if (index.byPath.has(asPath)) return index.byPath.get(asPath);

  const at = value.lastIndexOf('@');
  if (at > 0) {
    const base = value.slice(0, at);
    const suffix = value.slice(at + 1);
    const byUuid = index.byUuid.get(base) ?? index.byCompressed.get(base);
    if (byUuid) {
      const key = `${byUuid.mainUuid}@${suffix}`;
      return index.byUuid.get(key) ?? null;
    }
    const basePath = index.byPath.get(base) ?? index.byPath.get(path.resolve(base));
    const rootPath = index.byPath.get(path.resolve(index.projectRoot ?? '.', base.replaceAll('\\', '/')));
    const resolvedPath = basePath ?? rootPath;
    if (resolvedPath) return index.byPath.get(`${path.resolve(resolvedPath.assetPath)}@${suffix}`) ?? null;
  }
  return null;
}

export function collectUuidRefs(doc) {
  const refs = [];
  const walk = (value, elementIndex, pointer) => {
    if (Array.isArray(value)) {
      value.forEach((item, i) => walk(item, elementIndex, `${pointer}/${i}`));
      return;
    }
    if (!value || typeof value !== 'object') return;
    if (typeof value.__uuid__ === 'string') {
      refs.push({
        uuid: value.__uuid__,
        elementIndex,
        pointer,
        prop: pointer.replace(/^\/\d+/, '').replace(/^\//, ''),
      });
      return;
    }
    for (const [key, child] of Object.entries(value)) walk(child, elementIndex, `${pointer}/${key}`);
  };
  doc.forEach((el, i) => {
    if (el && typeof el === 'object') walk(el, i, `/${i}`);
  });
  return refs;
}

function nodeCatalog(doc) {
  const index = buildIndex(doc);
  const byId = new Map();
  for (const [id, node] of index.byId) {
    if (node?.__type__ === 'cc.Node') byId.set(id, { node: pathOf(doc, id), component: null });
  }
  for (const [id, el] of index.byId) {
    if (el && typeof el === 'object' && typeof el.node?.__id__ === 'number') {
      byId.set(id, {
        node: index.byId.get(el.node.__id__)?.__type__ === 'cc.Node' ? pathOf(doc, el.node.__id__) : null,
        component: el.__type__ ?? null,
      });
    }
  }
  return byId;
}

export function reverseRefs(projectRoot, targetRef, options = {}) {
  const scope = options.scope ?? 'all';
  const index = buildAssetIndex(projectRoot);
  const target = resolveAssetRef(index, targetRef);
  const needle = target?.uuid ?? String(targetRef ?? '');
  if (!needle) return { target: null, refs: [], files: 0 };
  const files = walkDocs(path.join(projectRoot, 'assets'), []).filter((file) => {
    if (scope === 'scene') return file.endsWith('.scene');
    if (scope === 'prefab') return file.endsWith('.prefab');
    return true;
  });
  const refs = [];
  for (const file of files) {
    let doc;
    try {
      doc = JSON.parse(fs.readFileSync(file, 'utf8'));
    } catch {
      continue;
    }
    if (!Array.isArray(doc)) continue;
    const catalog = nodeCatalog(doc);
    for (const ref of collectUuidRefs(doc)) {
      if (ref.uuid !== needle && !ref.uuid.startsWith(`${needle}@`)) continue;
      refs.push({
        file: path.resolve(file),
        relative: path.relative(projectRoot, file),
        node: catalog.get(ref.elementIndex)?.node ?? null,
        component: catalog.get(ref.elementIndex)?.component ?? null,
        pointer: ref.pointer,
        prop: ref.prop,
        uuid: ref.uuid,
      });
    }
  }
  return { target: target?.uuid ?? needle, path: target?.path ?? null, files: files.length, refs };
}

/** Rewrites `__uuid__` values in every scene/prefab below assets. */
export function replaceAssetRefs(projectRoot, fromRef, toRef, options = {}) {
  const index = buildAssetIndex(projectRoot);
  const fromEntry = resolveAssetRef(index, fromRef);
  const toEntry = resolveAssetRef(index, toRef);
  if (!fromEntry) throw new Error(`asset not found: ${fromRef}`);
  if (!toEntry) throw new Error(`asset not found: ${toRef}`);
  const from = fromEntry.uuid;
  const to = toEntry.uuid;
  const scope = options.scope ?? 'all';
  const apply = options.apply === true;

  const rewrite = (value, pointer, changes) => {
    if (Array.isArray(value)) {
      value.forEach((item, i) => rewrite(item, `${pointer}/${i}`, changes));
      return;
    }
    if (!value || typeof value !== 'object') return;
    if (typeof value.__uuid__ === 'string') {
      const current = value.__uuid__;
      if (current === from || current.startsWith(`${from}@`)) {
        const next = `${to}${current.slice(from.length)}`;
        value.__uuid__ = next;
        changes.push({ pointer: `${pointer}/__uuid__`, before: current, after: next });
      }
      return;
    }
    for (const [key, child] of Object.entries(value)) rewrite(child, `${pointer}/${key}`, changes);
  };

  const files = [];
  let total = 0;
  for (const file of walkDocs(path.join(projectRoot, 'assets'), [])) {
    if (scope === 'scene' && !file.endsWith('.scene')) continue;
    if (scope === 'prefab' && !file.endsWith('.prefab')) continue;
    const original = fs.readFileSync(file, 'utf8');
    const doc = JSON.parse(original);
    if (!Array.isArray(doc)) continue;
    const changes = [];
    rewrite(doc, '', changes);
    if (!changes.length) continue;
    total += changes.length;
    files.push({ file: path.resolve(file), relative: path.relative(projectRoot, file), original, doc, changes });
  }
  if (apply) {
    for (const entry of files) {
      writeTextSafe(entry.file, serializeLike(entry.original, entry.doc), {
        projectRoot,
        fingerprint: { sha1: sha1(entry.original) },
        force: options.force === true,
      });
    }
  }
  return {
    from,
    to,
    total,
    files: files.map(({ file, relative, changes }) => ({ file, relative, changes })),
  };
}
