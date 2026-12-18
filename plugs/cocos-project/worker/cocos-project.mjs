#!/usr/bin/env node
import fs from 'node:fs';
import path from 'node:path';
import { buildIndex, componentIdsOf, findNode, loadDoc } from './lib/doc.mjs';
import { addComponent, createNode, deleteComponent, deleteNode } from './lib/node.mjs';
import {
  applyPrefabInstance,
  createPrefabFromNode,
  instantiatePrefab,
  revertPrefabInstance,
  unpackPrefab,
} from './lib/prefab.mjs';
import { buildAssetIndex, collectUuidRefs, replaceAssetRefs, resolveAssetRef, reverseRefs } from './lib/assets.mjs';
import { buildScriptIndex, componentTypeRef, describeType, matchComponentType } from './lib/scripts.mjs';
import { validateDoc, validateProject } from './lib/validate.mjs';
import { nodeWorldTRS, updateNodeAdvanced } from './lib/transform.mjs';
import { getPath, setPath } from './lib/jsonpath.mjs';
import { assetGet, assetSet } from './lib/jsonasset.mjs';
import { runBatch } from './lib/batch.mjs';
import { copyScene, createScene, renameScene } from './lib/scene.mjs';
import { readMeta } from './lib/meta.mjs';
import { compressUuid } from './lib/uuid.mjs';
import {
  backupFiles,
  diffJson,
  findProjectRoot,
  fingerprintOf,
  listBackups,
  parseBool,
  readJsonFile,
  restoreBackup,
  serializeLike,
  writeTextSafe,
} from './lib/io.mjs';

function out(obj) {
  process.stdout.write(`${JSON.stringify(obj, null, 2)}\n`);
}

function die(msg) {
  process.stderr.write(`${msg}\n`);
  process.exit(1);
}

function parseArgs(argv) {
  const [cmd, ...rest] = argv;
  const opts = { _: [] };
  for (let i = 0; i < rest.length; i += 1) {
    const arg = rest[i];
    if (arg.startsWith('--')) {
      const raw = arg.slice(2);
      const eq = raw.indexOf('=');
      if (eq >= 0) {
        opts[raw.slice(0, eq)] = raw.slice(eq + 1);
        continue;
      }
      const next = rest[i + 1];
      if (next !== undefined && !next.startsWith('--')) {
        opts[raw] = next;
        i += 1;
      } else {
        opts[raw] = true;
      }
    } else {
      opts._.push(arg);
    }
  }
  return { cmd, opts };
}

function boolOpt(opts, key, fallback = false) {
  return parseBool(opts[key], fallback);
}

function numOpt(opts, key) {
  return opts[key] === undefined ? undefined : Number(opts[key]);
}

function jsonOpt(opts, key) {
  const fileOpt = opts[`${key}-file`];
  if (typeof fileOpt === 'string') return JSON.parse(fs.readFileSync(fileOpt, 'utf8'));
  if (typeof opts[key] === 'string') return JSON.parse(opts[key]);
  return undefined;
}

function requireOpt(opts, key) {
  if (opts[key] === undefined || opts[key] === null || opts[key] === '') die(`--${key} is required`);
  return String(opts[key]);
}

function fileOpt(opts, key = 'file') {
  return path.resolve(requireOpt(opts, key));
}

function projectOf(opts, file) {
  const explicit = opts.project ?? opts.projectRoot;
  if (explicit !== undefined) return path.resolve(String(explicit));
  if (file) return findProjectRoot(file);
  return findProjectRoot(process.cwd());
}

function commit(file, doc, text, opts, project, fingerprint) {
  return writeTextSafe(file, serializeLike(text, doc), {
    projectRoot: project,
    fingerprint,
    force: boolOpt(opts, 'force'),
  });
}

function walkFiles(dir, ext, acc = []) {
  let entries;
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true });
  } catch {
    return acc;
  }
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walkFiles(full, ext, acc);
    else if (entry.name.endsWith(ext)) acc.push(full);
  }
  return acc;
}

function componentsOn(doc, nodeRef, componentRef, scriptIndex) {
  const index = buildIndex(doc);
  const found = findNode(index, nodeRef);
  if (!found) die(`node not found: ${nodeRef}`);
  const components = componentIdsOf(found.el).map((id) => doc[id]).filter(Boolean);
  if (!componentRef) return { found, components };
  return {
    found,
    components: components.filter((comp) => matchComponentType(comp, componentRef, scriptIndex)),
  };
}

function describeComponent(comp, scriptIndex) {
  const resolved = describeType(scriptIndex, comp.__type__);
  return resolved ? { type: comp.__type__, resolved } : { type: comp.__type__ };
}

function metaUuid(file) {
  return readMeta(file)?.data?.uuid ?? null;
}

function main() {
  const { cmd, opts } = parseArgs(process.argv.slice(2));
  if (!cmd) die('usage: cocos-project.mjs <command> [options]');

  if (cmd === 'list') {
    const project = projectOf(opts);
    const files = [
      ...walkFiles(path.join(project, 'assets'), '.scene'),
      ...walkFiles(path.join(project, 'assets'), '.prefab'),
    ];
    out({
      ok: true,
      count: files.length,
      files: files.map((file) => ({ path: file, bytes: fs.statSync(file).size })),
    });
    return;
  }

  if (cmd === 'resolve') {
    const project = projectOf(opts);
    const ref = opts.uuid ?? opts.path;
    if (ref === undefined) die('--uuid or --path is required');
    const index = buildAssetIndex(project);
    const entry = resolveAssetRef(index, ref);
    out({
      ok: true,
      uuid: entry?.uuid ?? null,
      path: entry?.path ?? null,
      mainUuid: entry?.mainUuid ?? null,
      subId: entry?.subId ?? null,
      importer: entry?.importer ?? null,
      compressed: entry
        ? { short: compressUuid(entry.mainUuid, true), script: compressUuid(entry.mainUuid, false) }
        : null,
      indexed: index.byUuid.size,
    });
    return;
  }

  if (cmd === 'scripts') {
    const project = projectOf(opts);
    const index = buildScriptIndex(project);
    let entries = index.entries;
    if (opts.class) entries = entries.filter((entry) => entry.className === String(opts.class));
    if (opts.cid) entries = entries.filter((entry) => entry.cids.includes(String(opts.cid)));
    if (opts.path) {
      const wanted = path.resolve(String(opts.path));
      entries = entries.filter((entry) => entry.path === wanted || entry.relative === String(opts.path));
    }
    out({
      ok: true,
      count: entries.length,
      scripts: entries.map((entry) => ({
        cid: entry.cids[0],
        cids: entry.cids,
        className: entry.className,
        uuid: entry.uuid,
        path: entry.path,
        relative: entry.relative,
      })),
    });
    return;
  }

  if (cmd === 'refs') {
    const file = opts.file ? path.resolve(String(opts.file)) : undefined;
    const project = projectOf(opts, file);
    const target = opts.uuid ?? opts.path;
    if (target === undefined) die('--uuid or --path is required');
    const result = reverseRefs(project, target, { scope: opts.scope });
    if (file) result.refs = result.refs.filter((ref) => ref.file === file);
    out({ ok: true, ...result });
    return;
  }

  if (cmd === 'validate') {
    const file = opts.file ? path.resolve(String(opts.file)) : null;
    const project = projectOf(opts, file);
    const assetIndex = buildAssetIndex(project);
    if (file) {
      const { doc } = loadDoc(file);
      const result = validateDoc(doc, { file, assetIndex });
      const strict = boolOpt(opts, 'strict');
      out({
        ...result,
        ok: result.ok && (!strict || result.warnings.length === 0),
        file,
        strict,
      });
      return;
    }
    const result = validateProject(project, { assetIndex });
    const strict = boolOpt(opts, 'strict');
    out({
      ...result,
      ok: result.ok && (!strict || result.summary.warnings === 0),
      strict,
    });
    return;
  }

  if (cmd === 'asset-get') {
    const file = fileOpt(opts);
    out({ ok: true, ...assetGet(file, { prop: opts.prop }) });
    return;
  }

  if (cmd === 'asset-set') {
    const file = fileOpt(opts);
    const project = projectOf(opts, file);
    const value = jsonOpt(opts, 'value');
    if (value === undefined) die('--value or --value-file is required');
    const result = assetSet(file, {
      prop: requireOpt(opts, 'prop'),
      value,
      create: boolOpt(opts, 'create'),
      apply: boolOpt(opts, 'apply'),
      projectRoot: project,
      force: boolOpt(opts, 'force'),
      maxChanges: numOpt(opts, 'max-changes'),
    });
    out({ ok: true, ...result });
    return;
  }

  if (cmd === 'asset-replace') {
    const project = projectOf(opts);
    const result = replaceAssetRefs(project, requireOpt(opts, 'from'), requireOpt(opts, 'to'), {
      scope: opts.scope,
      apply: boolOpt(opts, 'apply'),
      force: boolOpt(opts, 'force'),
    });
    out({ ok: true, applied: boolOpt(opts, 'apply'), ...result });
    return;
  }

  if (cmd === 'batch') {
    const project = projectOf(opts);
    const ops = jsonOpt(opts, 'ops');
    if (!Array.isArray(ops)) die('--ops-file or --ops must contain a JSON array');
    const result = runBatch(ops, {
      projectRoot: project,
      apply: boolOpt(opts, 'apply'),
      force: boolOpt(opts, 'force'),
      stopOnError: boolOpt(opts, 'stop-on-error', true),
      maxChanges: numOpt(opts, 'max-changes'),
    });
    out(result);
    return;
  }

  if (cmd === 'diff') {
    const before = readJsonFile(path.resolve(requireOpt(opts, 'file-a'))).data;
    const after = readJsonFile(path.resolve(requireOpt(opts, 'file-b'))).data;
    const result = diffJson(before, after, { maxChanges: numOpt(opts, 'max-changes') ?? 500 });
    out({ ok: true, ...result });
    return;
  }

  if (cmd === 'scene-create') {
    const outFile = path.resolve(requireOpt(opts, 'out'));
    const project = projectOf(opts, outFile);
    out({
      ok: true,
      ...createScene(project, outFile, {
        name: opts.name,
        force: boolOpt(opts, 'force'),
        layer: numOpt(opts, 'layer'),
      }),
    });
    return;
  }

  if (cmd === 'scene-copy') {
    const from = path.resolve(requireOpt(opts, 'from'));
    const to = path.resolve(requireOpt(opts, 'to'));
    const project = projectOf(opts, to);
    out({
      ok: true,
      ...copyScene(project, from, to, { name: opts.name, force: boolOpt(opts, 'force') }),
    });
    return;
  }

  if (cmd === 'scene-rename') {
    const from = path.resolve(requireOpt(opts, 'from'));
    const to = path.resolve(requireOpt(opts, 'to'));
    const project = projectOf(opts, to);
    out({
      ok: true,
      ...renameScene(project, from, to, { name: opts.name, force: boolOpt(opts, 'force') }),
    });
    return;
  }

  if (cmd === 'backups') {
    const project = projectOf(opts);
    const action = opts.action ?? 'list';
    if (action === 'list') {
      out({ ok: true, backups: listBackups(project) });
      return;
    }
    if (action === 'restore') {
      const latest = listBackups(project)[0]?.time;
      const backup = opts.backup ? String(opts.backup) : latest;
      if (!backup) die('no backups found');
      const restored = restoreBackup(project, backup, opts.file ? path.resolve(String(opts.file)) : undefined);
      out({ ok: true, restored });
      return;
    }
    die(`unknown backups action: ${action}`);
  }

  if (cmd === 'prefab-instantiate') {
    const file = fileOpt(opts);
    const project = projectOf(opts, file);
    const source = path.resolve(requireOpt(opts, 'prefab'));
    if (!fs.existsSync(source)) die(`prefab not found: ${source}`);
    const prefabUuid = metaUuid(source) ?? buildAssetIndex(project).byPath.get(source)?.uuid;
    if (!prefabUuid) die(`missing .meta uuid for ${source}`);
    const { doc, text, fingerprint } = loadDoc(file);
    const sourceDoc = JSON.parse(fs.readFileSync(source, 'utf8'));
    let parentId;
    if (opts.parent) {
      const found = findNode(buildIndex(doc), String(opts.parent));
      if (!found) die(`parent node not found: ${opts.parent}`);
      parentId = found.id;
    }
    const result = instantiatePrefab(doc, {
      sourceDoc,
      prefabUuid,
      parentId,
      name: opts.name,
      unpacked: boolOpt(opts, 'unpacked'),
    });
    const write = opts.apply ? commit(file, doc, text, opts, project, fingerprint) : null;
    out({ ok: true, file, source, ...result, applied: !!opts.apply, backup: write?.backup ?? null });
    return;
  }

  if (cmd === 'prefab-apply' || cmd === 'prefab-revert') {
    const file = fileOpt(opts);
    const project = projectOf(opts, file);
    const { doc, text, fingerprint } = loadDoc(file);
    const found = findNode(buildIndex(doc), requireOpt(opts, 'node'));
    if (!found) die(`node not found: ${opts.node}`);
    const infoId = found.el._prefab?.__id__;
    const info = typeof infoId === 'number' ? doc[infoId] : null;
    if (!info?.instance) die(`node is not a prefab instance: ${opts.node}`);
    let sourceFile = opts.prefab ? path.resolve(String(opts.prefab)) : null;
    if (!sourceFile) {
      const assetRef = info.asset?.__uuid__;
      if (!assetRef) die('cannot determine the prefab asset; pass --prefab');
      const entry = resolveAssetRef(buildAssetIndex(project), assetRef);
      if (!entry) die(`prefab asset not found: ${assetRef}`);
      sourceFile = entry.assetPath ?? entry.path;
    }
    if (!fs.existsSync(sourceFile)) die(`prefab not found: ${sourceFile}`);
    const sourceText = fs.readFileSync(sourceFile, 'utf8');
    const sourceDoc = JSON.parse(sourceText);
    const sourceFingerprint = fingerprintOf(sourceFile);
    const prefabUuid = info.asset?.__uuid__ ?? metaUuid(sourceFile);
    const result = cmd === 'prefab-apply'
      ? applyPrefabInstance(doc, { nodeId: found.id, sourceDoc, sourceFile, prefabUuid })
      : revertPrefabInstance(doc, { nodeId: found.id, sourceDoc, sourceFile, prefabUuid });
    let sourceWrite = null;
    if (opts.apply) {
      if (cmd === 'prefab-apply') {
        sourceWrite = writeTextSafe(sourceFile, serializeLike(sourceText, sourceDoc), {
          projectRoot: project,
          fingerprint: sourceFingerprint,
          force: boolOpt(opts, 'force'),
        });
      }
      const targetWrite = commit(file, doc, text, opts, project, fingerprint);
      out({
        ok: true,
        file,
        node: result.path ?? String(opts.node),
        source: sourceFile,
        ...result,
        applied: true,
        backup: targetWrite.backup,
        sourceBackup: sourceWrite?.backup ?? null,
      });
      return;
    }
    out({ ok: true, file, node: result.path ?? String(opts.node), source: sourceFile, ...result, applied: false });
    return;
  }

  const file = fileOpt(opts);
  const { doc, text, fingerprint } = loadDoc(file);
  const project = projectOf(opts, file);
  const scriptIndex = buildScriptIndex(project);

  if (cmd === 'summary') {
    const { nodes, nodeByPath } = buildIndex(doc);
    const types = new Map();
    for (const el of doc) {
      const type = el?.__type__;
      if (typeof type === 'string') types.set(type, (types.get(type) ?? 0) + 1);
    }
    const scripts = [];
    for (const [type, count] of types) {
      const resolved = describeType(scriptIndex, type);
      if (resolved) scripts.push({ cid: type, count, ...resolved });
    }
    const refs = collectUuidRefs(doc);
    out({
      ok: true,
      file,
      bytes: text.length,
      elements: doc.length,
      nodes: nodes.length,
      uniquePaths: nodeByPath.size,
      types: [...types].sort((a, b) => b[1] - a[1]).slice(0, 30).map(([type, count]) => ({ type, count })),
      scripts: scripts.sort((a, b) => b.count - a.count),
      assetRefs: refs.length,
    });
    return;
  }

  if (cmd === 'nodes') {
    const { nodeByPath } = buildIndex(doc);
    const depth = opts.depth === undefined ? 999 : Number(opts.depth);
    const verbose = boolOpt(opts, 'verbose');
    const withTransform = boolOpt(opts, 'transform');
    const list = [...nodeByPath.entries()]
      .filter(([nodePath]) => nodePath.split('/').length <= depth + 1)
      .map(([nodePath, { el, id }]) => {
        const comps = componentIdsOf(el).map((compId) => doc[compId]).filter(Boolean);
        const item = {
          path: nodePath,
          active: el._active,
          components: verbose ? comps.map((comp) => describeComponent(comp, scriptIndex)) : comps.map((comp) => comp.__type__),
        };
        if (withTransform) {
          item.position = el._lpos;
          item.rotation = el._euler;
          item.scale = el._lscale;
          item.world = nodeWorldTRS(doc, id);
        }
        return item;
      });
    out({ ok: true, file, count: list.length, nodes: list });
    return;
  }

  if (cmd === 'get') {
    const { components } = componentsOn(doc, requireOpt(opts, 'node'), opts.component, scriptIndex);
    const props = opts.props ? String(opts.props).split(',').map((item) => item.trim()).filter(Boolean) : null;
    const result = components.map((comp) => {
      const base = describeComponent(comp, scriptIndex);
      if (props) {
        const picked = {};
        for (const prop of props) picked[prop] = getPath(comp, prop);
        return { ...base, props: picked };
      }
      const value = { ...comp };
      delete value.node;
      return { ...base, value };
    });
    out({ ok: true, file, node: opts.node, components: result });
    return;
  }

  if (cmd === 'set') {
    const { components } = componentsOn(doc, requireOpt(opts, 'node'), requireOpt(opts, 'component'), scriptIndex);
    const comp = components[0];
    if (!comp) die(`component not found on ${opts.node}: ${opts.component}`);
    const prop = requireOpt(opts, 'prop');
    let value = jsonOpt(opts, 'value');
    if (opts.asset !== undefined) {
      const entry = resolveAssetRef(buildAssetIndex(project), String(opts.asset));
      if (!entry) die(`asset not found: ${opts.asset}`);
      value = { __uuid__: entry.uuid };
    }
    if (value === undefined) die('--value, --value-file or --asset is required');
    const before = getPath(comp, prop);
    setPath(comp, prop, value, { create: boolOpt(opts, 'create') });
    const write = opts.apply ? commit(file, doc, text, opts, project, fingerprint) : null;
    out({
      ok: true,
      file,
      node: opts.node,
      component: comp.__type__,
      resolved: describeType(scriptIndex, comp.__type__),
      prop,
      before,
      value,
      applied: !!opts.apply,
      backup: write?.backup ?? null,
    });
    return;
  }

  if (cmd === 'node-create') {
    const result = createNode(doc, { parent: opts.parent, name: requireOpt(opts, 'name') });
    const write = opts.apply ? commit(file, doc, text, opts, project, fingerprint) : null;
    out({ ok: true, file, ...result, applied: !!opts.apply, backup: write?.backup ?? null });
    return;
  }

  if (cmd === 'node-delete') {
    const result = deleteNode(doc, { path: requireOpt(opts, 'node') });
    const write = opts.apply ? commit(file, doc, text, opts, project, fingerprint) : null;
    out({ ok: true, file, ...result, elements: doc.length, applied: !!opts.apply, backup: write?.backup ?? null });
    return;
  }

  if (cmd === 'node-update') {
    const result = updateNodeAdvanced(doc, {
      path: requireOpt(opts, 'node'),
      name: opts.name === undefined ? undefined : String(opts.name),
      active: opts.active === undefined ? undefined : parseBool(opts.active),
      position: jsonOpt(opts, 'position'),
      rotation: jsonOpt(opts, 'rotation'),
      scale: jsonOpt(opts, 'scale'),
      layer: numOpt(opts, 'layer'),
      mobility: numOpt(opts, 'mobility'),
      parent: opts.parent,
      siblingIndex: numOpt(opts, 'sibling-index'),
      keepWorldTransform: boolOpt(opts, 'keep-world-transform', true),
      worldPosition: jsonOpt(opts, 'world-position'),
      worldRotation: jsonOpt(opts, 'world-rotation'),
      worldScale: jsonOpt(opts, 'world-scale'),
    });
    const write = opts.apply ? commit(file, doc, text, opts, project, fingerprint) : null;
    out({ ok: true, file, ...result, applied: !!opts.apply, backup: write?.backup ?? null });
    return;
  }

  if (cmd === 'component-add') {
    const type = componentTypeRef(scriptIndex, requireOpt(opts, 'type'));
    const properties = jsonOpt(opts, 'props') ?? jsonOpt(opts, 'properties');
    const result = addComponent(doc, { node: requireOpt(opts, 'node'), type, properties });
    const write = opts.apply ? commit(file, doc, text, opts, project, fingerprint) : null;
    out({ ok: true, file, ...result, applied: !!opts.apply, backup: write?.backup ?? null });
    return;
  }

  if (cmd === 'component-delete') {
    const { components } = componentsOn(doc, requireOpt(opts, 'node'), requireOpt(opts, 'component'), scriptIndex);
    const comp = components[0];
    if (!comp) die(`component not found on ${opts.node}: ${opts.component}`);
    const result = deleteComponent(doc, { node: opts.node, component: comp.__type__ });
    const write = opts.apply ? commit(file, doc, text, opts, project, fingerprint) : null;
    out({ ok: true, file, ...result, elements: doc.length, applied: !!opts.apply, backup: write?.backup ?? null });
    return;
  }

  if (cmd === 'prefab-create') {
    const target = path.resolve(requireOpt(opts, 'out'));
    const project = projectOf(opts, target);
    const exists = fs.existsSync(target) || fs.existsSync(`${target}.meta`);
    if (exists && !boolOpt(opts, 'force')) die(`file already exists: ${target}`);
    const backup = exists ? backupFiles([target, `${target}.meta`], project, 'prefab-create') : null;
    const result = createPrefabFromNode(doc, {
      node: requireOpt(opts, 'node'),
      out: target,
      name: opts.name,
      projectRoot: project,
    });
    out({ ok: true, source: file, ...result, backup: backup?.entries?.[0]?.backupPath ?? null });
    return;
  }

  if (cmd === 'prefab-unpack') {
    const result = unpackPrefab(doc, { node: requireOpt(opts, 'node') });
    const write = opts.apply ? commit(file, doc, text, opts, project, fingerprint) : null;
    out({ ok: true, file, ...result, applied: !!opts.apply, backup: write?.backup ?? null });
    return;
  }

  die(`unknown command: ${cmd}`);
}

try {
  main();
} catch (error) {
  die(String(error?.stack ?? error));
}
