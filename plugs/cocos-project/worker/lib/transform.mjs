import { buildIndex, findNode, subtreeNodeIds } from './doc.mjs';
import { pathOf, updateNode } from './node.mjs';

export { rootContainerId } from './doc.mjs';

const DEG = Math.PI / 180;
const RAD = 180 / Math.PI;

function clamp(value, min, max) {
  return Math.max(min, Math.min(max, value));
}

export function vec3(x = 0, y = 0, z = 0) {
  return { __type__: 'cc.Vec3', x, y, z };
}

export function quat(x = 0, y = 0, z = 0, w = 1) {
  return { __type__: 'cc.Quat', x, y, z, w };
}

/** Cocos `Quat.fromEuler` order: YXZ, angles in degrees. */
export function quatFromEuler(euler = {}) {
  const x = (euler.x ?? 0) * DEG * 0.5;
  const y = (euler.y ?? 0) * DEG * 0.5;
  const z = (euler.z ?? 0) * DEG * 0.5;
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

/** Inverse of `quatFromEuler`; returns an equivalent YXZ representation. */
export function eulerFromQuat(q = {}) {
  const m = mat4FromTRS({ x: 0, y: 0, z: 0 }, q, { x: 1, y: 1, z: 1 });
  const R00 = m[0]; const R10 = m[1]; const R20 = m[2];
  const R01 = m[4]; const R11 = m[5]; const R12 = m[9];
  const R02 = m[8];
  const sz = clamp(R10, -1, 1);
  if (Math.abs(sz) > 0.999999) {
    const sign = Math.sign(sz) || 1;
    return vec3(0, Math.atan2(R02, -sign * R01) * RAD, (sign * Math.PI / 2) * RAD);
  }
  return vec3(
    Math.atan2(-R12, R11) * RAD,
    Math.atan2(-R20, R00) * RAD,
    Math.atan2(sz, Math.hypot(R00, R20)) * RAD,
  );
}

export function mat4Identity() {
  return [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1];
}

/** Column-major TRS: translation in m[12..14]. */
export function mat4FromTRS(t = {}, r = {}, s = {}) {
  const tx = t.x ?? 0; const ty = t.y ?? 0; const tz = t.z ?? 0;
  const sx = s.x ?? 1; const sy = s.y ?? 1; const sz = s.z ?? 1;
  const { x = 0, y = 0, z = 0, w = 1 } = r;
  const x2 = x + x; const y2 = y + y; const z2 = z + z;
  const xx = x * x2; const xy = x * y2; const xz = x * z2;
  const yy = y * y2; const yz = y * z2; const zz = z * z2;
  const wx = w * x2; const wy = w * y2; const wz = w * z2;
  return [
    (1 - (yy + zz)) * sx, (xy + wz) * sx, (xz - wy) * sx, 0,
    (xy - wz) * sy, (1 - (xx + zz)) * sy, (yz + wx) * sy, 0,
    (xz + wy) * sz, (yz - wx) * sz, (1 - (xx + yy)) * sz, 0,
    tx, ty, tz, 1,
  ];
}

export function mat4Multiply(a, b) {
  const out = new Array(16);
  for (let col = 0; col < 4; col += 1) {
    for (let row = 0; row < 4; row += 1) {
      out[col * 4 + row] =
        a[row] * b[col * 4] +
        a[4 + row] * b[col * 4 + 1] +
        a[8 + row] * b[col * 4 + 2] +
        a[12 + row] * b[col * 4 + 3];
    }
  }
  return out;
}

export function mat4Invert(m) {
  const a = m.slice();
  const inv = mat4Identity();
  for (let col = 0; col < 4; col += 1) {
    let pivot = col;
    for (let row = col + 1; row < 4; row += 1) {
      if (Math.abs(a[row * 4 + col]) > Math.abs(a[pivot * 4 + col])) pivot = row;
    }
    if (Math.abs(a[pivot * 4 + col]) < 1e-12) return null;
    if (pivot !== col) {
      for (let j = 0; j < 4; j += 1) {
        [a[col * 4 + j], a[pivot * 4 + j]] = [a[pivot * 4 + j], a[col * 4 + j]];
        [inv[col * 4 + j], inv[pivot * 4 + j]] = [inv[pivot * 4 + j], inv[col * 4 + j]];
      }
    }
    const div = a[col * 4 + col];
    for (let j = 0; j < 4; j += 1) {
      a[col * 4 + j] /= div;
      inv[col * 4 + j] /= div;
    }
    for (let row = 0; row < 4; row += 1) {
      if (row === col) continue;
      const factor = a[row * 4 + col];
      if (factor === 0) continue;
      for (let j = 0; j < 4; j += 1) {
        a[row * 4 + j] -= factor * a[col * 4 + j];
        inv[row * 4 + j] -= factor * inv[col * 4 + j];
      }
    }
  }
  return inv;
}

export function mat4Decompose(m) {
  const c0 = [m[0], m[1], m[2]];
  const c1 = [m[4], m[5], m[6]];
  const c2 = [m[8], m[9], m[10]];
  let sx = Math.hypot(...c0);
  const sy = Math.hypot(...c1);
  const sz = Math.hypot(...c2);
  const cross = [
    c1[1] * c2[2] - c1[2] * c2[1],
    c1[2] * c2[0] - c1[0] * c2[2],
    c1[0] * c2[1] - c1[1] * c2[0],
  ];
  const det = c0[0] * cross[0] + c0[1] * cross[1] + c0[2] * cross[2];
  if (det < 0) sx = -sx;
  const r0 = c0.map((v) => (sx ? v / sx : 0));
  const r1 = c1.map((v) => (sy ? v / sy : 0));
  const r2 = c2.map((v) => (sz ? v / sz : 0));

  // Row/column accesses below follow the column-major rotation matrix.
  const m00 = r0[0]; const m01 = r1[0]; const m02 = r2[0];
  const m10 = r0[1]; const m11 = r1[1]; const m12 = r2[1];
  const m20 = r0[2]; const m21 = r1[2]; const m22 = r2[2];
  let x;
  let y;
  let z;
  let w;
  const trace = m00 + m11 + m22;
  if (trace > 0) {
    const s = Math.sqrt(trace + 1) * 2;
    w = 0.25 * s;
    x = (m21 - m12) / s;
    y = (m02 - m20) / s;
    z = (m10 - m01) / s;
  } else if (m00 > m11 && m00 > m22) {
    const s = Math.sqrt(1 + m00 - m11 - m22) * 2;
    w = (m21 - m12) / s;
    x = 0.25 * s;
    y = (m01 + m10) / s;
    z = (m02 + m20) / s;
  } else if (m11 > m22) {
    const s = Math.sqrt(1 + m11 - m00 - m22) * 2;
    w = (m02 - m20) / s;
    x = (m01 + m10) / s;
    y = 0.25 * s;
    z = (m12 + m21) / s;
  } else {
    const s = Math.sqrt(1 + m22 - m00 - m11) * 2;
    w = (m10 - m01) / s;
    x = (m02 + m20) / s;
    y = (m12 + m21) / s;
    z = 0.25 * s;
  }
  return {
    position: vec3(m[12], m[13], m[14]),
    rotation: { __type__: 'cc.Quat', x, y, z, w },
    scale: vec3(sx, sy, sz),
  };
}

export function nodeWorldMatrix(doc, id) {
  const chain = [];
  const seen = new Set();
  let cur = id;
  while (typeof cur === 'number' && !seen.has(cur)) {
    seen.add(cur);
    const el = doc[cur];
    if (!el || el.__type__ !== 'cc.Node') break;
    chain.unshift(el);
    cur = el._parent?.__id__;
  }
  let world = mat4Identity();
  for (const node of chain) {
    const local = mat4FromTRS(node._lpos, node._lrot, node._lscale);
    world = mat4Multiply(world, local);
  }
  return world;
}

export function nodeWorldTRS(doc, id) {
  const trs = mat4Decompose(nodeWorldMatrix(doc, id));
  return { ...trs, euler: eulerFromQuat(trs.rotation) };
}

export function setNodeWorldTRS(doc, id, world) {
  if (!Array.isArray(world) || world.length !== 16) throw new Error('world matrix must be a 16-element array');
  const parentId = doc[id]?._parent?.__id__;
  const parentWorld = typeof parentId === 'number' ? nodeWorldMatrix(doc, parentId) : mat4Identity();
  const inverse = mat4Invert(parentWorld);
  if (!inverse) throw new Error(`parent transform is not invertible: ${pathOf(doc, id)}`);
  const local = mat4Multiply(inverse, world);
  const trs = mat4Decompose(local);
  const node = doc[id];
  node._lpos = trs.position;
  node._lrot = trs.rotation;
  node._lscale = trs.scale;
  node._euler = eulerFromQuat(trs.rotation);
  return { id, path: pathOf(doc, id) };
}

function matrixFromTRSInput(value) {
  if (!value) return mat4Identity();
  if (Array.isArray(value) && value.length === 16) return value;
  if (value.matrix && Array.isArray(value.matrix) && value.matrix.length === 16) return value.matrix;
  if (value.position || value.rotation || value.scale) {
    return mat4FromTRS(value.position, quatFromEuler(value.rotation ?? value.euler ?? {}), value.scale);
  }
  return mat4Identity();
}

export function setNodeWorldTransform(doc, id, input) {
  const world = matrixFromTRSInput(input);
  return setNodeWorldTRS(doc, id, world);
}

export function reparentNode(doc, id, newParentId, options = {}) {
  const node = doc[id];
  if (!node || node.__type__ !== 'cc.Node') throw new Error(`node not found: ${id}`);
  const parent = doc[newParentId];
  if (!parent || (parent.__type__ !== 'cc.Node' && parent.__type__ !== 'cc.Scene')) {
    throw new Error(`parent node not found: ${newParentId}`);
  }
  if (subtreeNodeIds(doc, id).includes(newParentId)) {
    throw new Error('cannot reparent a node below itself');
  }
  const keepWorld = options.keepWorldTransform !== false;
  const world = keepWorld ? nodeWorldMatrix(doc, id) : null;
  const oldParentId = node._parent?.__id__;
  if (typeof oldParentId === 'number' && doc[oldParentId]?._children) {
    doc[oldParentId]._children = doc[oldParentId]._children.filter((ref) => ref?.__id__ !== id);
  }
  parent._children = parent._children ?? [];
  const at = options.siblingIndex === undefined
    ? parent._children.length
    : clamp(Number(options.siblingIndex), 0, parent._children.length);
  parent._children.splice(at, 0, { __id__: id });
  node._parent = { __id__: newParentId };
  if (keepWorld && world) setNodeWorldTRS(doc, id, world);
  return { id, path: pathOf(doc, id) };
}

export function siblingIndex(doc, id) {
  const parentId = doc[id]?._parent?.__id__;
  if (typeof parentId !== 'number') return -1;
  return (doc[parentId]?._children ?? []).findIndex((ref) => ref?.__id__ === id);
}

export function moveSibling(doc, id, toIndex) {
  const parentId = doc[id]?._parent?.__id__;
  if (typeof parentId !== 'number') throw new Error(`node has no parent: ${pathOf(doc, id)}`);
  const children = doc[parentId]?._children ?? [];
  const from = children.findIndex((ref) => ref?.__id__ === id);
  if (from < 0) throw new Error(`node is not listed by its parent: ${pathOf(doc, id)}`);
  const [item] = children.splice(from, 1);
  const at = clamp(Number(toIndex), 0, children.length);
  children.splice(at, 0, item);
  return { id, path: pathOf(doc, id), index: at };
}

export function nodeIndexById(doc) {
  return buildIndex(doc);
}

/** Node update plus reparenting, sibling order and world-space transform writes. */
export function updateNodeAdvanced(doc, input) {
  const ref = input.path ?? input.node ?? input.uuid;
  const index = buildIndex(doc);
  const found = findNode(index, ref);
  if (!found) throw new Error(`node not found: ${ref}`);
  updateNode(doc, { ...input, path: ref });
  const id = found.id;
  if (input.parent !== undefined && input.parent !== null && input.parent !== '') {
    const parent = findNode(index, input.parent);
    if (!parent) throw new Error(`parent node not found: ${input.parent}`);
    reparentNode(doc, id, parent.id, {
      keepWorldTransform: input.keepWorldTransform !== false,
      siblingIndex: input.siblingIndex,
    });
  } else if (input.siblingIndex !== undefined) {
    moveSibling(doc, id, input.siblingIndex);
  }
  if (input.worldPosition || input.worldRotation || input.worldScale) {
    const current = nodeWorldTRS(doc, id);
    const position = input.worldPosition ?? current.position;
    const rotation = input.worldRotation ?? eulerFromQuat(current.rotation);
    const scale = input.worldScale ?? current.scale;
    setNodeWorldTRS(doc, id, mat4FromTRS(position, quatFromEuler(rotation), scale));
  }
  return { id, path: pathOf(doc, id) };
}
