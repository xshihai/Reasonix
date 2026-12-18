import path from 'node:path';
import { backupFiles, diffJson, readJsonFile, restoreBackup, serializeLike, writeTextSafe } from './io.mjs';
import { buildIndex, componentIdsOf, findNode } from './doc.mjs';
import { setPath } from './jsonpath.mjs';
import { buildAssetIndex, resolveAssetRef } from './assets.mjs';
import { buildScriptIndex, matchComponentType } from './scripts.mjs';
import { updateNodeAdvanced } from './transform.mjs';

function loadFile(cache, projectRoot, ref) {
  const file = path.resolve(projectRoot, ref);
  if (!cache.has(file)) {
    const { data, text, fingerprint } = readJsonFile(file);
    cache.set(file, { file, data, text, fingerprint, before: structuredClone(data) });
  }
  return cache.get(file);
}

function findComponent(doc, nodeRef, componentRef, scriptIndex) {
  const index = buildIndex(doc);
  const found = findNode(index, nodeRef);
  if (!found) throw new Error(`node not found: ${nodeRef}`);
  const id = componentIdsOf(found.el).find((compId) => matchComponentType(doc[compId], componentRef, scriptIndex));
  if (id === undefined) throw new Error(`component not found on ${nodeRef}: ${componentRef}`);
  return doc[id];
}

function applyOperation(op, context) {
  const { cache, projectRoot, scriptIndex, assetIndex } = context;
  if (!op.file) throw new Error('op.file is required');
  const entry = loadFile(cache, projectRoot, op.file);
  if (op.op === 'component_set') {
    const comp = findComponent(entry.data, op.node, op.component, scriptIndex);
    let value = op.value;
    if (op.asset !== undefined && op.asset !== null) {
      const resolved = resolveAssetRef(assetIndex, op.asset);
      if (!resolved) throw new Error(`asset not found: ${op.asset}`);
      value = { __uuid__: resolved.uuid };
    }
    if (value === undefined) throw new Error('component_set requires value or asset');
    setPath(comp, op.prop, value, { create: op.create === true });
    return { file: entry.file, node: op.node, component: op.component, prop: op.prop };
  }
  if (op.op === 'node_update') {
    const result = updateNodeAdvanced(entry.data, { ...op, path: op.node ?? op.path });
    return { file: entry.file, ...result };
  }
  if (op.op === 'asset_set') {
    if (op.prop === undefined) throw new Error('asset_set requires prop');
    setPath(entry.data, op.prop, op.value, { create: op.create === true });
    return { file: entry.file, prop: op.prop };
  }
  throw new Error(`unknown batch op: ${op.op}`);
}

/**
 * Applies property-level operations in memory, returns per-file diffs, and writes
 * them as one transaction when `apply` is true.
 */
export function runBatch(ops, options = {}) {
  const projectRoot = path.resolve(options.projectRoot || '.');
  const apply = options.apply === true;
  const force = options.force === true;
  const maxChanges = options.maxChanges ?? 200;
  const stopOnError = options.stopOnError !== false;
  const cache = new Map();
  const scriptIndex = buildScriptIndex(projectRoot);
  const assetIndex = buildAssetIndex(projectRoot);
  const results = [];

  for (const op of ops) {
    try {
      const result = applyOperation(op, { cache, projectRoot, scriptIndex, assetIndex });
      results.push({ ok: true, op: op.op, ...result });
    } catch (error) {
      results.push({ ok: false, op: op.op, file: op.file ?? null, error: String(error.message ?? error) });
      if (stopOnError) break;
    }
  }

  const files = [];
  for (const entry of cache.values()) {
    const diff = diffJson(entry.before, entry.data, { maxChanges });
    if (!diff.changes.length) continue;
    files.push({ file: entry.file, relative: path.relative(projectRoot, entry.file), diff });
  }

  let backup = null;
  if (apply && files.length) {
    backup = backupFiles(files.map((entry) => entry.file), projectRoot, 'batch');
    const changed = new Set(files.map((entry) => entry.file));
    try {
      for (const entry of cache.values()) {
        if (!changed.has(entry.file)) continue;
        writeTextSafe(entry.file, serializeLike(entry.text, entry.data), {
          projectRoot,
          fingerprint: entry.fingerprint,
          force,
          backup: false,
        });
      }
    } catch (error) {
      if (backup?.dir) restoreBackup(projectRoot, backup.dir);
      throw error;
    }
  }

  return {
    ok: results.every((result) => result.ok),
    applied: apply,
    backup: backup?.dir ?? null,
    results,
    files,
  };
}
