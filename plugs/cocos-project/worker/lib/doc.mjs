import fs from 'node:fs';
import { sha1 } from './io.mjs';

/**
 * A .scene/.prefab is a flat JSON array. Every `__id__` is an index into that array,
 * so structural edits must keep the array compact and remap every reference.
 */
export function loadDoc(file) {
  const text = fs.readFileSync(file, 'utf8');
  const doc = JSON.parse(text);
  if (!Array.isArray(doc)) {
    throw new Error(`not a Cocos scene/prefab document (expected a JSON array): ${file}`);
  }
  return { file, text, doc, fingerprint: { sha1: sha1(text), size: Buffer.byteLength(text) } };
}

export function saveDoc(file, doc, originalText) {
  const pretty = originalText === undefined ? true : originalText.includes('\n');
  fs.writeFileSync(file, pretty ? JSON.stringify(doc, null, 2) : JSON.stringify(doc));
}

export function isPrefabDoc(doc) {
  return doc[0]?.__type__ === 'cc.Prefab';
}

export function isSceneDoc(doc) {
  return doc[0]?.__type__ === 'cc.SceneAsset';
}

/** The element that owns top-level children: cc.Scene for a scene, root cc.Node for a prefab. */
export function rootContainerId(doc) {
  if (doc[0]?.__type__ === 'cc.SceneAsset') return doc[0]?.scene?.__id__ ?? 1;
  if (doc[0]?.__type__ === 'cc.Prefab') return doc[0]?.data?.__id__ ?? 1;
  return 1;
}

export function buildIndex(doc) {
  const byId = new Map();
  doc.forEach((el, i) => byId.set(i, el));
  const nodes = [];
  doc.forEach((el, i) => {
    if (el?.__type__ === 'cc.Node') nodes.push({ el, id: i });
  });
  const pathOf = (el) => {
    const parts = [];
    let cur = el;
    const seen = new Set();
    while (cur && cur.__type__ === 'cc.Node') {
      if (seen.has(cur)) break;
      seen.add(cur);
      parts.unshift(cur._name || '<unnamed>');
      const pid = cur._parent?.__id__;
      cur = pid === undefined ? null : byId.get(pid);
    }
    return parts.join('/');
  };
  const nodeByPath = new Map();
  for (const n of nodes) {
    let p = pathOf(n.el);
    if (!p) p = n.el._name || `<node-${n.id}>`;
    if (nodeByPath.has(p)) {
      let k = 2;
      while (nodeByPath.has(`${p}[${k}]`)) k++;
      p = `${p}[${k}]`;
    }
    nodeByPath.set(p, n);
  }
  return { byId, nodes, nodeByPath };
}

export function findNode(index, ref) {
  if (ref === undefined || ref === null || ref === '') return null;
  const direct = index.nodeByPath.get(String(ref));
  if (direct) return direct;
  const wanted = String(ref);
  for (const n of index.nodes) {
    if (n.el._id === wanted) return n;
  }
  return null;
}

export function childrenIdsOf(node) {
  return (node?._children ?? []).map((ref) => ref?.__id__).filter((id) => typeof id === 'number');
}

export function componentIdsOf(node) {
  return (node?._components ?? []).map((ref) => ref?.__id__).filter((id) => typeof id === 'number');
}

export function prefabInfoIdOf(node) {
  const id = node?._prefab?.__id__;
  return typeof id === 'number' ? id : null;
}

/** Every node id in the subtree rooted at (and including) startId. */
export function subtreeNodeIds(doc, startId) {
  const out = [];
  const stack = [startId];
  const seen = new Set();
  while (stack.length) {
    const id = stack.pop();
    if (seen.has(id)) continue;
    seen.add(id);
    out.push(id);
    const node = doc[id];
    if (node?.__type__ === 'cc.Node') {
      for (const childId of childrenIdsOf(node)) stack.push(childId);
    }
  }
  return out;
}

/**
 * Removes elements by id, then rewrites every `{__id__}` in the remaining document.
 * References to removed elements become `null`, which is what the editor writes for
 * an empty object reference.
 */
export function removeElements(doc, removing) {
  const map = new Map();
  const next = [];
  for (let i = 0; i < doc.length; i++) {
    if (removing.has(i)) {
      map.set(i, null);
      continue;
    }
    map.set(i, next.length);
    next.push(doc[i]);
  }
  remapReferences(next, map);
  return next;
}

export function remapReferences(doc, map) {
  const walk = (holder, key) => {
    const value = holder[key];
    if (Array.isArray(value)) {
      // Arrays never keep null placeholders: a destroyed reference is removed, which is
      // what the editor writes for _children / _components / typed object arrays.
      for (let i = value.length - 1; i >= 0; i--) {
        const item = value[i];
        if (item && typeof item === 'object' && typeof item.__id__ === 'number') {
          const target = map.get(item.__id__);
          if (target === undefined || target === null) value.splice(i, 1);
          else item.__id__ = target;
        } else {
          walk(value, i);
        }
      }
      return;
    }
    if (value && typeof value === 'object') {
      if (typeof value.__id__ === 'number') {
        const target = map.get(value.__id__);
        holder[key] = target === undefined || target === null ? null : { __id__: target };
        return;
      }
      for (const k of Object.keys(value)) walk(value, k);
    }
  };
  for (let i = 0; i < doc.length; i++) walk(doc, i);
}

export function appendElement(doc, element) {
  doc.push(element);
  return doc.length - 1;
}
