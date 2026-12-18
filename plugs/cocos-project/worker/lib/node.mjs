import {
  appendElement,
  buildIndex,
  componentIdsOf,
  findNode,
  isPrefabDoc,
  prefabInfoIdOf,
  removeElements,
  rootContainerId,
  subtreeNodeIds,
} from './doc.mjs';
import { generateLocalId } from './uuid.mjs';

const LAYER_2D = 33554432;

function vec3(x = 0, y = 0, z = 0) {
  return { __type__: 'cc.Vec3', x, y, z };
}

function quat(x = 0, y = 0, z = 0, w = 1) {
  return { __type__: 'cc.Quat', x, y, z, w };
}

/** Euler degrees -> quaternion, matching cc.Quat.fromEuler (YXZ order). */
function eulerToQuat(euler) {
  const half = (0.5 * Math.PI) / 180;
  const x = (euler.x ?? 0) * half;
  const y = (euler.y ?? 0) * half;
  const z = (euler.z ?? 0) * half;
  const sx = Math.sin(x); const cx = Math.cos(x);
  const sy = Math.sin(y); const cy = Math.cos(y);
  const sz = Math.sin(z); const cz = Math.cos(z);
  return quat(
    sx * cy * cz + cx * sy * sz,
    cx * sy * cz + sx * cy * sz,
    cx * cy * sz - sx * sy * cz,
    cx * cy * cz - sx * sy * sz,
  );
}

export function pathOf(doc, id) {
  const parts = [];
  const seen = new Set();
  let cur = id;
  while (typeof cur === 'number' && !seen.has(cur)) {
    seen.add(cur);
    const el = doc[cur];
    if (!el || el.__type__ !== 'cc.Node') break;
    parts.unshift(el._name || '<unnamed>');
    cur = el._parent?.__id__;
  }
  return parts.join('/');
}

function rootNodeId(doc) {
  return doc[0]?.data?.__id__ ?? 1;
}

function appendPrefabInfo(doc) {
  return appendElement(doc, {
    __type__: 'cc.PrefabInfo',
    root: { __id__: rootNodeId(doc) },
    asset: { __id__: 0 },
    fileId: generateLocalId(),
    instance: null,
    targetOverrides: null,
    nestedPrefabInstanceRoots: null,
  });
}

export function createNode(doc, { parent, name }) {
  const index = buildIndex(doc);
  const parentNode = parent ? findNode(index, parent) : null;
  if (parent && !parentNode) throw new Error(`parent node not found: ${parent}`);
  const parentId = parentNode ? parentNode.id : rootContainerId(doc);
  const prefab = isPrefabDoc(doc);
  const layer = parentNode?.el._layer ?? LAYER_2D;

  const id = appendElement(doc, {
    __type__: 'cc.Node',
    _name: name || 'New Node',
    _objFlags: 0,
    __editorExtras__: {},
    _parent: { __id__: parentId },
    _children: [],
    _active: true,
    _components: [],
    _prefab: null,
    _lpos: vec3(),
    _lrot: quat(),
    _lscale: vec3(1, 1, 1),
    _mobility: 0,
    _layer: layer,
    _euler: vec3(),
    _id: prefab ? '' : generateLocalId(),
  });
  const node = doc[id];

  const parentEl = doc[parentId];
  parentEl._children = parentEl._children ?? [];
  parentEl._children.push({ __id__: id });
  if (prefab) {
    node._prefab = { __id__: appendPrefabInfo(doc) };
  }
  return { id, path: pathOf(doc, id) };
}

export function deleteNode(doc, { path, uuid }) {
  const index = buildIndex(doc);
  const found = findNode(index, path || uuid);
  if (!found) throw new Error(`node not found: ${path ?? uuid}`);

  const removing = new Set();
  for (const nodeId of subtreeNodeIds(doc, found.id)) {
    removing.add(nodeId);
    const node = doc[nodeId];
    for (const compId of componentIdsOf(node)) {
      removing.add(compId);
      const infoId = doc[compId]?.__prefab?.__id__;
      if (typeof infoId === 'number') removing.add(infoId);
    }
    const infoId = prefabInfoIdOf(node);
    if (infoId !== null) removing.add(infoId);
  }

  const next = removeElements(doc, removing);
  doc.length = 0;
  doc.push(...next);
  return { removed: removing.size };
}

export function updateNode(doc, { path, uuid, name, active, position, rotation, scale, layer, mobility }) {
  const index = buildIndex(doc);
  const found = findNode(index, path || uuid);
  if (!found) throw new Error(`node not found: ${path ?? uuid}`);
  const node = found.el;

  if (name !== undefined) node._name = name;
  if (active !== undefined) node._active = Boolean(active);
  if (position) node._lpos = vec3(position.x ?? 0, position.y ?? 0, position.z ?? 0);
  if (scale) node._lscale = vec3(scale.x ?? 1, scale.y ?? 1, scale.z ?? 1);
  if (rotation) {
    node._euler = vec3(rotation.x ?? 0, rotation.y ?? 0, rotation.z ?? 0);
    node._lrot = eulerToQuat(rotation);
  }
  if (layer !== undefined) node._layer = layer;
  if (mobility !== undefined) node._mobility = mobility;

  return { id: found.id, path: pathOf(doc, found.id) };
}

export function addComponent(doc, { node, type, properties }) {
  if (!type) throw new Error('component type is required');
  const index = buildIndex(doc);
  const found = findNode(index, node);
  if (!found) throw new Error(`node not found: ${node}`);
  const prefab = isPrefabDoc(doc);

  const id = appendElement(doc, {
    __type__: type,
    _name: '',
    _objFlags: 0,
    ...(type.startsWith('cc.') ? { __editorExtras__: {} } : {}),
    node: { __id__: found.id },
    _enabled: true,
    __prefab: null,
    _id: prefab ? '' : generateLocalId(),
    ...(properties ?? {}),
  });
  const comp = doc[id];

  const nodeEl = doc[found.id];
  nodeEl._components = nodeEl._components ?? [];
  nodeEl._components.push({ __id__: id });
  if (prefab) {
    comp.__prefab = { __id__: appendElement(doc, { __type__: 'cc.CompPrefabInfo', fileId: generateLocalId() }) };
  }
  return { id, node: pathOf(doc, found.id), component: type };
}

export function deleteComponent(doc, { node, component }) {
  const index = buildIndex(doc);
  const found = findNode(index, node);
  if (!found) throw new Error(`node not found: ${node}`);

  const target = componentIdsOf(found.el).find((id) => {
    const type = doc[id]?.__type__ ?? '';
    return type === component || type.includes(component);
  });
  if (target === undefined) throw new Error(`component not found on ${node}: ${component}`);

  const removing = new Set([target]);
  const infoId = doc[target]?.__prefab?.__id__;
  if (typeof infoId === 'number') removing.add(infoId);

  const next = removeElements(doc, removing);
  doc.length = 0;
  doc.push(...next);
  return { removed: 1 };
}
