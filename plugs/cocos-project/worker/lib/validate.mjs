import fs from 'node:fs';
import path from 'node:path';
import { buildIndex } from './doc.mjs';
import { pathOf } from './node.mjs';
import { collectUuidRefs } from './assets.mjs';

const ID_KEYS = new Set(['__id__']);

function add(list, code, message, extra = {}) {
  list.push({ code, message, ...extra });
}

/**
 * Structural checks that do not need the editor: document roots, `__id__`
 * references, node/component symmetry, local id uniqueness and asset uuids.
 */
export function validateDoc(doc, options = {}) {
  const file = options.file ?? null;
  const assetIndex = options.assetIndex ?? null;
  const errors = [];
  const warnings = [];
  const stats = {
    elements: doc.length,
    nodes: 0,
    components: 0,
    uuidRefs: 0,
    missingAssets: 0,
  };

  if (!Array.isArray(doc)) {
    add(errors, 'NOT_ARRAY', 'document root must be a JSON array');
    return { ok: false, errors, warnings, stats };
  }
  if (!doc.length) {
    add(errors, 'EMPTY_DOC', 'document is empty');
    return { ok: false, errors, warnings, stats };
  }

  const root = doc[0];
  const isScene = root?.__type__ === 'cc.SceneAsset';
  const isPrefab = root?.__type__ === 'cc.Prefab';
  if (!isScene && !isPrefab) {
    add(errors, 'BAD_ROOT', 'document root must be cc.SceneAsset or cc.Prefab', { actual: root?.__type__ });
  }
  const rootRef = isScene ? root?.scene?.__id__ : isPrefab ? root?.data?.__id__ : undefined;
  if (typeof rootRef !== 'number' || !doc[rootRef]) {
    add(errors, 'BAD_ROOT_REF', `${isScene ? 'scene' : 'data'} must reference an element`);
  } else if (isScene && doc[rootRef].__type__ !== 'cc.Scene') {
    add(errors, 'BAD_SCENE', 'cc.SceneAsset.scene must reference cc.Scene');
  } else if (isPrefab && doc[rootRef].__type__ !== 'cc.Node') {
    add(errors, 'BAD_PREFAB', 'cc.Prefab.data must reference cc.Node');
  }

  const walkRefs = (value, pointer) => {
    if (Array.isArray(value)) {
      value.forEach((item, i) => walkRefs(item, `${pointer}/${i}`));
      return;
    }
    if (!value || typeof value !== 'object') return;
    if ('__id__' in value) {
      const id = value.__id__;
      if (!Number.isInteger(id)) {
        add(errors, 'INVALID_ID_REF', `__id__ must be an integer at ${pointer}`, { pointer, actual: id });
      } else if (id < 0 || id >= doc.length) {
        add(errors, 'DANGLING_ID_REF', `__id__ ${id} is outside the document at ${pointer}`, { pointer, id });
      }
      return;
    }
    for (const [key, child] of Object.entries(value)) {
      if (!ID_KEYS.has(key)) walkRefs(child, `${pointer}/${key}`);
    }
  };
  doc.forEach((el, i) => walkRefs(el, `/${i}`));

  const localIds = new Map();
  const fileIds = new Map();
  const index = buildIndex(doc);

  for (const [id, el] of index.byId) {
    if (!el || typeof el !== 'object') continue;
    if (el.__type__ === 'cc.Node') {
      stats.nodes += 1;
      if (typeof el._id === 'string' && el._id) {
        if (localIds.has(el._id)) {
          add(errors, 'DUPLICATE_LOCAL_ID', `duplicate node _id ${el._id}`, { id: el._id, nodes: [localIds.get(el._id), id] });
        } else {
          localIds.set(el._id, id);
        }
        if (isPrefab) {
          add(warnings, 'PREFAB_NODE_ID', `prefab node ${pathOf(doc, id)} has a non-empty _id`, { node: pathOf(doc, id) });
        }
      } else if (isScene) {
        add(warnings, 'MISSING_NODE_ID', `scene node ${pathOf(doc, id)} has no _id`, { node: pathOf(doc, id) });
      }

      const parentRef = el._parent?.__id__;
      if (typeof parentRef === 'number') {
        const parent = doc[parentRef];
        if (!parent) {
          add(errors, 'BAD_PARENT', `node ${pathOf(doc, id)} has a dangling parent`, { node: pathOf(doc, id) });
        } else if (parent.__type__ !== 'cc.Node' && parent.__type__ !== 'cc.Scene') {
          add(errors, 'BAD_PARENT_TYPE', `node ${pathOf(doc, id)} parent is ${parent.__type__}`, { node: pathOf(doc, id) });
        } else {
          const children = parent._children ?? [];
          if (!children.some((ref) => ref?.__id__ === id)) {
            add(warnings, 'PARENT_NOT_LINKED', `parent of ${pathOf(doc, id)} does not list the node`, { node: pathOf(doc, id) });
          }
        }
      }

      const childIds = new Set();
      for (const ref of el._children ?? []) {
        const childId = ref?.__id__;
        if (typeof childId !== 'number') continue;
        if (childIds.has(childId)) {
          add(errors, 'DUPLICATE_CHILD', `node ${pathOf(doc, id)} lists child ${childId} twice`, { node: pathOf(doc, id), child: childId });
        }
        childIds.add(childId);
        const child = doc[childId];
        if (!child || child.__type__ !== 'cc.Node') {
          add(errors, 'BAD_CHILD', `node ${pathOf(doc, id)} has a non-node child ${childId}`, { node: pathOf(doc, id), child: childId });
        } else if (child._parent?.__id__ !== id) {
          add(errors, 'CHILD_PARENT_MISMATCH', `child ${pathOf(doc, childId)} does not point back to ${pathOf(doc, id)}`, { node: pathOf(doc, childId) });
        }
      }

      const componentIds = new Set();
      for (const ref of el._components ?? []) {
        const compId = ref?.__id__;
        if (typeof compId !== 'number') continue;
        if (componentIds.has(compId)) {
          add(errors, 'DUPLICATE_COMPONENT', `node ${pathOf(doc, id)} lists component ${compId} twice`, { node: pathOf(doc, id), component: compId });
        }
        componentIds.add(compId);
        const comp = doc[compId];
        if (!comp) {
          add(errors, 'BAD_COMPONENT', `node ${pathOf(doc, id)} has a dangling component ${compId}`, { node: pathOf(doc, id), component: compId });
        } else if (comp.node?.__id__ !== id) {
          add(errors, 'COMPONENT_NODE_MISMATCH', `component ${comp.__type__} on ${pathOf(doc, id)} does not point back`, { node: pathOf(doc, id), component: comp.__type__ });
        } else {
          stats.components += 1;
        }
      }

      const seen = new Set();
      let cur = id;
      while (typeof cur === 'number') {
        if (seen.has(cur)) {
          add(errors, 'PARENT_CYCLE', `parent cycle at ${pathOf(doc, id)}`, { node: pathOf(doc, id) });
          break;
        }
        seen.add(cur);
        cur = doc[cur]?._parent?.__id__;
      }
    }

    if (el.__type__ === 'cc.PrefabInfo' || el.__type__ === 'cc.CompPrefabInfo') {
      if (el.fileId) {
        if (fileIds.has(el.fileId)) {
          add(errors, 'DUPLICATE_FILE_ID', `duplicate ${el.__type__}.fileId ${el.fileId}`, { fileId: el.fileId });
        } else {
          fileIds.set(el.fileId, id);
        }
      }
    }

    if (typeof el.node?.__id__ === 'number' && el.__type__ !== 'cc.Node') {
      const owner = el.node.__id__;
      if (doc[owner]?.__type__ === 'cc.Node' && !(doc[owner]._components ?? []).some((ref) => ref?.__id__ === id)) {
        add(warnings, 'COMPONENT_NOT_LINKED', `${el.__type__} is not listed by its node`, { component: el.__type__, node: pathOf(doc, owner) });
      }
    }
  }

  if (isScene) {
    const scene = doc[rootRef];
    for (const ref of scene?._children ?? []) {
      const id = ref?.__id__;
      const child = doc[id];
      if (!child || child.__type__ !== 'cc.Node') {
        add(errors, 'BAD_SCENE_CHILD', `cc.Scene child ${id} is not a cc.Node`, { child: id });
      } else if (child._parent?.__id__ !== rootRef) {
        add(errors, 'SCENE_CHILD_PARENT', `scene child ${pathOf(doc, id)} does not point back to cc.Scene`, { node: pathOf(doc, id) });
      }
    }
  }

  for (const ref of collectUuidRefs(doc)) {
    stats.uuidRefs += 1;
    if (!assetIndex || !ref.uuid) continue;
    const found = assetIndex.byUuid.get(ref.uuid) ?? assetIndex.byCompressed.get(ref.uuid);
    if (found) continue;
    stats.missingAssets += 1;
    const at = ref.uuid.indexOf('@');
    if (at > 0) {
      const main = ref.uuid.slice(0, at);
      const mainFound = assetIndex.byUuid.get(main) ?? assetIndex.byCompressed.get(main);
      if (mainFound) {
        add(warnings, 'MISSING_SUB_ASSET', `sub-asset ${ref.uuid} is not declared by ${main}`, { uuid: ref.uuid, pointer: ref.pointer });
        continue;
      }
    }
    add(warnings, 'MISSING_ASSET', `asset uuid ${ref.uuid} is not in the project`, { uuid: ref.uuid, pointer: ref.pointer });
  }

  return { ok: errors.length === 0, errors, warnings, stats };
}

export function validateProject(projectRoot, options = {}) {
  const assetIndex = options.assetIndex ?? null;
  const files = [];
  const walk = (dir) => {
    let entries;
    try {
      entries = fs.readdirSync(dir, { withFileTypes: true });
    } catch {
      return;
    }
    for (const entry of entries) {
      if (entry.isDirectory()) {
        if (!['node_modules', '.git', 'library', 'temp', 'build', 'dist', 'output'].includes(entry.name)) {
          walk(path.join(dir, entry.name));
        }
      } else if (entry.name.endsWith('.scene') || entry.name.endsWith('.prefab')) {
        files.push(path.join(dir, entry.name));
      }
    }
  };
  walk(path.join(projectRoot, 'assets'));
  const results = [];
  const summary = { files: 0, errors: 0, warnings: 0 };
  for (const file of files) {
    let doc;
    try {
      doc = fs.readFileSync(file, 'utf8');
      doc = JSON.parse(doc);
    } catch (error) {
      results.push({ file, ok: false, errors: [{ code: 'PARSE_ERROR', message: String(error.message ?? error) }], warnings: [] });
      summary.errors += 1;
      continue;
    }
    const result = validateDoc(doc, { file, assetIndex });
    results.push({ file, relative: path.relative(projectRoot, file), ...result });
    summary.files += 1;
    summary.errors += result.errors.length;
    summary.warnings += result.warnings.length;
  }
  return { ok: summary.errors === 0, summary, results };
}
