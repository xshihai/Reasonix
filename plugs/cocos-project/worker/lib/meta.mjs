import fs from 'node:fs';
import path from 'node:path';
import { uuidV4 } from './uuid.mjs';

const META_SUFFIX = '.meta';

/** Versions used when a project has no existing asset of the same importer to copy from. */
const FALLBACK_VERS = {
  scene: '1.1.50',
  prefab: '1.1.50',
  directory: '1.2.0',
  typescript: '4.0.24',
  image: '1.0.27',
  material: '1.0.21',
  'animation-clip': '2.0.4',
  'audio-clip': '1.0.0',
  fbx: '2.3.14',
  gltf: '2.3.14',
};

/** asset files whose .meta must not be regenerated blindly */
const JSON_IMPORTERS = new Set(['scene', 'prefab']);

export function metaPathOf(assetPath) {
  return `${assetPath}${META_SUFFIX}`;
}

export function readMeta(assetPath) {
  const file = metaPathOf(assetPath);
  if (!fs.existsSync(file)) return null;
  const text = fs.readFileSync(file, 'utf8');
  return { file, text, data: JSON.parse(text) };
}

/**
 * Writes JSON the way the original file was formatted: indented when it had line breaks,
 * compact otherwise. Cocos writes both shapes (scene/prefab meta are usually pretty,
 * others single-line), so preserving the shape avoids noisy diffs.
 */
export function writeJsonLike(file, data, originalText) {
  const pretty = originalText === undefined ? true : originalText.includes('\n');
  const text = pretty ? `${JSON.stringify(data, null, 2)}\n` : JSON.stringify(data);
  fs.writeFileSync(file, text);
}

/** Merges `patch` into an existing .meta, keeping every unknown field untouched. */
export function updateMeta(assetPath, patch) {
  const meta = readMeta(assetPath);
  if (!meta) return null;
  const data = { ...meta.data, ...patch };
  writeJsonLike(meta.file, data, meta.text);
  return data;
}

export function writeMeta(assetPath, data) {
  const file = metaPathOf(assetPath);
  const original = fs.existsSync(file) ? fs.readFileSync(file, 'utf8') : undefined;
  writeJsonLike(file, data, original);
  return file;
}

export function detectMetaVersion(projectRoot, importer) {
  const assets = path.join(projectRoot, 'assets');
  if (fs.existsSync(assets)) {
    const stack = [assets];
    while (stack.length) {
      const dir = stack.pop();
      let entries;
      try {
        entries = fs.readdirSync(dir, { withFileTypes: true });
      } catch {
        continue;
      }
      for (const entry of entries) {
        if (entry.isDirectory()) {
          stack.push(path.join(dir, entry.name));
          continue;
        }
        if (!entry.name.endsWith(META_SUFFIX)) continue;
        try {
          const meta = JSON.parse(fs.readFileSync(path.join(dir, entry.name), 'utf8'));
          if (meta?.importer === importer && typeof meta.ver === 'string') return meta.ver;
        } catch {
          // ignore unreadable metas; the fallback table still answers
        }
      }
    }
  }
  return FALLBACK_VERS[importer] ?? '1.0.0';
}

export function createMeta(projectRoot, assetPath, importer, userData = {}) {
  const data = {
    ver: detectMetaVersion(projectRoot, importer),
    importer,
    imported: true,
    uuid: uuidV4(),
    files: JSON_IMPORTERS.has(importer) ? ['.json'] : [],
    subMetas: {},
    userData,
  };
  writeMeta(assetPath, data);
  return data;
}

/**
 * Indexes every .meta under assets: full uuid -> asset path, plus `uuid@subId` for
 * sub-assets. A sub-asset reports the parent asset file, matching how the editor
 * resolves references.
 */
export function buildUuidIndex(projectRoot) {
  const assets = path.join(projectRoot, 'assets');
  const map = new Map();
  const collect = (meta, file, prefix) => {
    if (meta?.uuid) map.set(meta.uuid, prefix ? `${file}@${prefix}` : file);
    for (const [subId, sub] of Object.entries(meta?.subMetas ?? {})) {
      collect(sub, file, prefix ? `${prefix}/${subId}` : subId);
    }
  };
  if (!fs.existsSync(assets)) return map;
  const stack = [assets];
  while (stack.length) {
    const dir = stack.pop();
    let entries;
    try {
      entries = fs.readdirSync(dir, { withFileTypes: true });
    } catch {
      continue;
    }
    for (const entry of entries) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        stack.push(full);
      } else if (entry.name.endsWith(META_SUFFIX)) {
        try {
          const meta = JSON.parse(fs.readFileSync(full, 'utf8'));
          collect(meta, full.slice(0, -META_SUFFIX.length), '');
        } catch {
          // ignore unreadable metas, consistent with the previous index build
        }
      }
    }
  }
  return map;
}
