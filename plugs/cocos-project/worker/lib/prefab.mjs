import fs from 'node:fs';
import path from 'node:path';
import { buildIndex, findNode, isSceneDoc, removeElements, remapReferences, subtreeNodeIds } from './doc.mjs';
import { pathOf } from './node.mjs';
import { generateLocalId } from './uuid.mjs';
import { createMeta } from './meta.mjs';
import { rootContainerId } from './transform.mjs';

/**
 * Exports a node subtree as a standalone .prefab.
 *
 * Identity rules follow the editor: prefab nodes/components carry an empty _id, and every
 * node gets a cc.PrefabInfo (fileId) while every component gets a cc.CompPrefabInfo.
 * References that pointed outside the exported subtree cannot survive and become null.
 */
export function createPrefabFromNode(sourceDoc, { node, out, name, projectRoot }) {
  const index = buildIndex(sourceDoc);
  const found = findNode(index, node);
  if (!found) throw new Error(`node not found: ${node}`);
  if (found.el.__type__ !== 'cc.Node') throw new Error('only a cc.Node can become a prefab root');
  if (found.el._prefab?.instance) {
    throw new Error('node is a prefab instance; unpack it before creating a new prefab');
  }

  const prefabName = name || found.el._name || 'NewPrefab';
  const newDoc = [null];
  const map = new Map();
  const nodeOrder = [];

  const emitNode = (oldId) => {
    const src = sourceDoc[oldId];
    const clone = structuredClone(src);
    clone._id = '';
    const newId = newDoc.length;
    map.set(oldId, newId);
    newDoc.push(clone);
    nodeOrder.push(newId);

    for (const ref of clone._children ?? []) {
      if (ref && typeof ref.__id__ === 'number') emitNode(ref.__id__);
    }
    for (const ref of src._components ?? []) {
      if (!ref || typeof ref.__id__ !== 'number') continue;
      const comp = structuredClone(sourceDoc[ref.__id__]);
      comp._id = '';
      const compId = newDoc.length;
      map.set(ref.__id__, compId);
      newDoc.push(comp);
    }
  };

  emitNode(found.id);
  remapReferences(newDoc, map);

  const rootId = map.get(found.id);
  newDoc[rootId]._parent = null;

  for (const nodeId of nodeOrder) {
    const nodeEl = newDoc[nodeId];
    nodeEl._prefab = { __id__: newDoc.length };
    newDoc.push({
      __type__: 'cc.PrefabInfo',
      root: { __id__: rootId },
      asset: { __id__: 0 },
      fileId: generateLocalId(),
      instance: null,
      targetOverrides: null,
      nestedPrefabInstanceRoots: null,
    });
    for (const compRef of nodeEl._components ?? []) {
      const comp = newDoc[compRef?.__id__];
      if (!comp) continue;
      comp.__prefab = { __id__: newDoc.length };
      newDoc.push({ __type__: 'cc.CompPrefabInfo', fileId: generateLocalId() });
    }
  }

  newDoc[0] = {
    __type__: 'cc.Prefab',
    _name: prefabName,
    _objFlags: 0,
    __editorExtras__: {},
    _native: '',
    data: { __id__: rootId },
    optimizationPolicy: 0,
    persistent: false,
  };

  fs.mkdirSync(path.dirname(out), { recursive: true });
  const meta = createMeta(projectRoot, out, 'prefab', { syncNodeName: prefabName });
  fs.writeFileSync(out, `${JSON.stringify(newDoc, null, 2)}\n`);

  return {
    file: out,
    meta: `${out}.meta`,
    name: prefabName,
    uuid: meta.uuid,
    elements: newDoc.length,
    nodes: nodeOrder.length,
  };
}

const AUX_TYPES = new Set([
  'cc.PrefabInstance',
  'cc.PropertyOverrideInfo',
  'cc.TargetInfo',
  'cc.TargetOverrideInfo',
  'cc.MountedChildrenInfo',
  'cc.MountedComponentsInfo',
]);

function prefabRootId(doc) {
  return doc[0]?.data?.__id__ ?? 1;
}

function reachableIds(doc) {
  const seen = new Set();
  const stack = [0];
  const visit = (value) => {
    if (Array.isArray(value)) {
      for (const item of value) visit(item);
      return;
    }
    if (value && typeof value === 'object') {
      if (typeof value.__id__ === 'number') {
        if (!seen.has(value.__id__)) {
          seen.add(value.__id__);
          stack.push(value.__id__);
        }
        return;
      }
      for (const key of Object.keys(value)) visit(value[key]);
    }
  };
  while (stack.length) {
    const id = stack.pop();
    if (doc[id]) visit(doc[id]);
  }
  return seen;
}

/**
 * Breaks a prefab instance back into regular nodes. In a scene every node/component loses
 * its _prefab/__prefab; inside a prefab the node keeps its cc.PrefabInfo (identity within
 * the asset) and only the instance binding is dropped. Only instance bookkeeping that the
 * edit left unreachable is removed, so other instances sharing the asset stay intact.
 */
export function unpackPrefab(doc, { node }) {
  const index = buildIndex(doc);
  const found = findNode(index, node);
  if (!found) throw new Error(`node not found: ${node}`);
  const info = found.el._prefab ? doc[found.el._prefab.__id__] : null;
  if (!info?.instance) throw new Error(`node is not a prefab instance: ${node}`);

  const path = pathOf(doc, found.id);
  const scene = isSceneDoc(doc);
  const nodeIds = subtreeNodeIds(doc, found.id);

  for (const nodeId of nodeIds) {
    const el = doc[nodeId];
    if (scene) {
      el._prefab = null;
    } else {
      const nodeInfo = el._prefab ? doc[el._prefab.__id__] : null;
      if (nodeInfo) {
        nodeInfo.instance = null;
        nodeInfo.fileId = generateLocalId();
        nodeInfo.root = { __id__: prefabRootId(doc) };
        nodeInfo.asset = { __id__: 0 };
      }
    }
    for (const compRef of el._components ?? []) {
      const comp = doc[compRef?.__id__];
      if (!comp) continue;
      if (scene) {
        comp.__prefab = null;
      } else {
        const compInfo = comp.__prefab ? doc[comp.__prefab.__id__] : null;
        if (compInfo) compInfo.fileId = generateLocalId();
      }
    }
  }

  const reachable = reachableIds(doc);
  const removing = new Set();
  doc.forEach((el, i) => {
    if (el && AUX_TYPES.has(el.__type__) && !reachable.has(i)) removing.add(i);
  });
  if (removing.size) {
    const next = removeElements(doc, removing);
    doc.length = 0;
    doc.push(...next);
  }
  return { node: path, unpacked: nodeIds.length };
}

function reachableFrom(doc, startId) {
  const seen = new Set([startId]);
  const stack = [startId];
  const visit = (value) => {
    if (Array.isArray(value)) {
      for (const item of value) visit(item);
      return;
    }
    if (!value || typeof value !== 'object') return;
    if (typeof value.__id__ === 'number') {
      if (value.__id__ !== 0 && !seen.has(value.__id__)) {
        seen.add(value.__id__);
        stack.push(value.__id__);
      }
      return;
    }
    for (const child of Object.values(value)) visit(child);
  };
  while (stack.length) {
    const id = stack.pop();
    if (doc[id]) visit(doc[id]);
  }
  return seen;
}

function remapClone(value, map) {
  if (Array.isArray(value)) return value.map((item) => remapClone(item, map));
  if (!value || typeof value !== 'object') return value;
  if (typeof value.__id__ === 'number') {
    if (value.__id__ === 0) return { __id__: 0 };
    return { __id__: map.get(value.__id__) ?? value.__id__ };
  }
  const out = {};
  for (const [key, child] of Object.entries(value)) out[key] = remapClone(child, map);
  return out;
}

function cloneSubtree(sourceDoc, rootId, targetDoc) {
  const ids = [...reachableFrom(sourceDoc, rootId)];
  const map = new Map();
  let next = targetDoc.length;
  for (const id of ids) {
    map.set(id, next);
    next += 1;
  }
  for (const id of ids) targetDoc.push(remapClone(structuredClone(sourceDoc[id]), map));
  return { ids, map };
}

/**
 * Clones a prefab subtree into a scene or another prefab. The root `cc.PrefabInfo`
 * keeps the source `fileId` so `apply`/`revert` can match elements later.
 */
export function instantiatePrefab(targetDoc, options) {
  const { sourceDoc, prefabUuid, parentId, name, unpacked = false } = options;
  if (sourceDoc?.[0]?.__type__ !== 'cc.Prefab') throw new Error('source is not a cc.Prefab');
  const sourceRootId = sourceDoc[0]?.data?.__id__;
  if (typeof sourceRootId !== 'number' || !sourceDoc[sourceRootId]) {
    throw new Error('prefab has no root node');
  }
  const targetPrefab = targetDoc[0]?.__type__ === 'cc.Prefab';
  const { ids, map } = cloneSubtree(sourceDoc, sourceRootId, targetDoc);
  const rootId = map.get(sourceRootId);
  const root = targetDoc[rootId];
  const parent = parentId ?? rootContainerId(targetDoc);
  if (!targetDoc[parent]) throw new Error(`parent not found: ${parent}`);
  if (targetDoc[parent].__type__ !== 'cc.Node' && targetDoc[parent].__type__ !== 'cc.Scene') {
    throw new Error('parent must be a cc.Node or cc.Scene');
  }
  root._parent = { __id__: parent };
  if (name) root._name = name;

  for (const id of ids) {
    const el = targetDoc[map.get(id)];
    if (!el || typeof el !== 'object') continue;
    if (el.__type__ === 'cc.Node' || typeof el.node?.__id__ === 'number') {
      el._id = targetPrefab ? '' : generateLocalId();
    }
  }

  const sourceRootInfo = sourceDoc[sourceRootId]?._prefab?.__id__;
  const rootInfoId = typeof sourceRootInfo === 'number' ? map.get(sourceRootInfo) : null;
  let instanceId = null;

  if (unpacked) {
    const rootInfo = rootContainerId(targetDoc);
    for (const id of ids) {
      const el = targetDoc[map.get(id)];
      if (!el || typeof el !== 'object') continue;
      if (el.__type__ === 'cc.PrefabInfo') {
        el.instance = null;
        el.asset = null;
        el.fileId = generateLocalId();
        el.root = { __id__: rootInfo };
      } else if (el.__type__ === 'cc.CompPrefabInfo') {
        el.fileId = generateLocalId();
      } else if (el.__type__ === 'cc.PrefabInstance') {
        el.propertyOverrides = [];
      }
    }
    if (!targetPrefab) {
      for (const id of ids) {
        const el = targetDoc[map.get(id)];
        if (!el || typeof el !== 'object') continue;
        if (el.__type__ === 'cc.Node') el._prefab = null;
        else if (typeof el.node?.__id__ === 'number') el.__prefab = null;
      }
    }
  } else {
    if (rootInfoId === null || !targetDoc[rootInfoId]) {
      throw new Error('prefab root has no cc.PrefabInfo');
    }
    instanceId = targetDoc.length;
    targetDoc.push({
      __type__: 'cc.PrefabInstance',
      fileId: generateLocalId(),
      prefabRootNode: { __id__: rootId },
      mount: { __id__: rootInfoId },
      propertyOverrides: [],
      mountedChildren: [],
      mountedComponents: [],
      removedComponents: [],
      removedNodes: [],
      nestedPrefabInstanceRoots: null,
      targetOverrides: null,
    });
    const info = targetDoc[rootInfoId];
    info.root = { __id__: rootId };
    info.asset = { __uuid__: prefabUuid };
    info.instance = { __id__: instanceId };
    for (const id of ids) {
      const el = targetDoc[map.get(id)];
      if (!el || el.__type__ !== 'cc.PrefabInfo') continue;
      if (el.instance === null || el.instance === undefined) el.instance = { __id__: instanceId };
      if (el.asset && el.asset.__id__ === 0 && !el.asset.__uuid__) el.asset = { __uuid__: prefabUuid };
    }
  }

  targetDoc[parent]._children = targetDoc[parent]._children ?? [];
  targetDoc[parent]._children.push({ __id__: rootId });

  let nodes = 0;
  let components = 0;
  for (const id of ids) {
    const el = targetDoc[map.get(id)];
    if (el?.__type__ === 'cc.Node') nodes += 1;
    else if (el && typeof el === 'object' && typeof el.node?.__id__ === 'number') components += 1;
  }
  return { id: rootId, path: pathOf(targetDoc, rootId), nodes, components, instance: instanceId, unpacked };
}

function sourceFileIds(sourceDoc) {
  const map = new Map();
  sourceDoc.forEach((el, id) => {
    if (!el || typeof el !== 'object') return;
    if (el.__type__ === 'cc.Node' && typeof el._prefab?.__id__ === 'number') {
      const info = sourceDoc[el._prefab.__id__];
      if (info?.fileId) map.set(info.fileId, { kind: 'node', id, element: el });
    } else if (typeof el.__prefab?.__id__ === 'number') {
      const info = sourceDoc[el.__prefab.__id__];
      if (info?.fileId) map.set(info.fileId, { kind: 'component', id, element: el });
    }
  });
  return map;
}

function instanceOf(doc, nodeId) {
  const node = doc[nodeId];
  const info = typeof node?._prefab?.__id__ === 'number' ? doc[node._prefab.__id__] : null;
  const instance = typeof info?.instance?.__id__ === 'number' ? doc[info.instance.__id__] : null;
  return { node, info, instance };
}

function copyProps(from, to, exclude) {
  const changed = [];
  for (const key of Object.keys(from)) {
    if (exclude.has(key)) continue;
    if (JSON.stringify(from[key]) === JSON.stringify(to[key])) continue;
    to[key] = structuredClone(from[key]);
    changed.push(key);
  }
  return changed;
}

const NODE_EXCLUDE = new Set(['__type__', '_parent', '_children', '_components', '_prefab', '_id']);
const COMPONENT_EXCLUDE = new Set(['__type__', 'node', '__prefab', '_id', '_name', '_objFlags']);

function instanceElements(doc, nodeId, instanceId) {
  const out = [];
  for (const id of subtreeNodeIds(doc, nodeId)) {
    const node = doc[id];
    if (!node || node.__type__ !== 'cc.Node') continue;
    const info = typeof node._prefab?.__id__ === 'number' ? doc[node._prefab.__id__] : null;
    const belongs = id === nodeId || info?.instance?.__id__ === instanceId;
    if (!belongs) continue;
    out.push({ kind: 'node', id, element: node, fileId: info?.fileId });
    for (const ref of node._components ?? []) {
      const comp = doc[ref?.__id__];
      if (!comp || typeof comp !== 'object') continue;
      const infoComp = typeof comp.__prefab?.__id__ === 'number' ? doc[comp.__prefab.__id__] : null;
      out.push({ kind: 'component', id: ref.__id__, element: comp, fileId: infoComp?.fileId });
    }
  }
  return out;
}

/** Copies instance properties back into the source prefab and clears property overrides. */
export function applyPrefabInstance(targetDoc, options) {
  const { nodeId, sourceDoc, sourceFile, prefabUuid } = options;
  const { node, info, instance } = instanceOf(targetDoc, nodeId);
  if (!node || node.__type__ !== 'cc.Node') throw new Error(`node not found: ${nodeId}`);
  if (!info || !instance) throw new Error(`node is not a prefab instance: ${pathOf(targetDoc, nodeId)}`);
  if (prefabUuid && info.asset?.__uuid__ && info.asset.__uuid__ !== prefabUuid) {
    throw new Error(`prefab asset does not match: ${info.asset.__uuid__}`);
  }
  const source = sourceFileIds(sourceDoc);
  const instanceId = info.instance.__id__;
  let appliedNodes = 0;
  let appliedComponents = 0;
  const fields = [];
  for (const entry of instanceElements(targetDoc, nodeId, instanceId)) {
    const match = entry.fileId ? source.get(entry.fileId) : null;
    if (!match || match.kind !== entry.kind) continue;
    const changed = copyProps(
      entry.element,
      match.element,
      entry.kind === 'node' ? NODE_EXCLUDE : COMPONENT_EXCLUDE,
    );
    if (!changed.length) continue;
    if (entry.kind === 'node') appliedNodes += 1;
    else appliedComponents += 1;
    for (const field of changed) fields.push(`${entry.kind}:${entry.element._name || match.element._name || ''}.${field}`);
  }
  instance.propertyOverrides = [];
  const warnings = [];
  for (const key of ['mountedChildren', 'mountedComponents', 'removedComponents', 'removedNodes']) {
    if ((instance[key] ?? []).length) warnings.push(`${key} is a structural override and was not applied`);
  }
  return { prefab: sourceFile, appliedNodes, appliedComponents, fields, warnings };
}

/** Copies source prefab properties back into the instance and clears overrides. */
export function revertPrefabInstance(targetDoc, options) {
  const { nodeId, sourceDoc, sourceFile, prefabUuid } = options;
  const { node, info, instance } = instanceOf(targetDoc, nodeId);
  if (!node || node.__type__ !== 'cc.Node') throw new Error(`node not found: ${nodeId}`);
  if (!info || !instance) throw new Error(`node is not a prefab instance: ${pathOf(targetDoc, nodeId)}`);
  if (prefabUuid && info.asset?.__uuid__ && info.asset.__uuid__ !== prefabUuid) {
    throw new Error(`prefab asset does not match: ${info.asset.__uuid__}`);
  }
  const source = sourceFileIds(sourceDoc);
  const instanceId = info.instance.__id__;
  let revertedNodes = 0;
  let revertedComponents = 0;
  const fields = [];
  for (const entry of instanceElements(targetDoc, nodeId, instanceId)) {
    const match = entry.fileId ? source.get(entry.fileId) : null;
    if (!match || match.kind !== entry.kind) continue;
    const changed = copyProps(
      match.element,
      entry.element,
      entry.kind === 'node' ? NODE_EXCLUDE : COMPONENT_EXCLUDE,
    );
    if (!changed.length) continue;
    if (entry.kind === 'node') revertedNodes += 1;
    else revertedComponents += 1;
    for (const field of changed) fields.push(`${entry.kind}:${entry.element._name || match.element._name || ''}.${field}`);
  }
  instance.propertyOverrides = [];
  const warnings = [];
  for (const key of ['mountedChildren', 'mountedComponents', 'removedComponents', 'removedNodes']) {
    if ((instance[key] ?? []).length) warnings.push(`${key} is a structural override and was not reverted`);
  }
  return { prefab: sourceFile, revertedNodes, revertedComponents, fields, warnings };
}
