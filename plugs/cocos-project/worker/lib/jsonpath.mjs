const FORBIDDEN = new Set(['__proto__', 'prototype', 'constructor']);

function partsOf(dotted) {
  return String(dotted)
    .split('.')
    .map((part) => part.trim())
    .filter((part) => part.length > 0);
}

export function getPath(obj, dotted) {
  let cur = obj;
  for (const part of partsOf(dotted)) {
    if (cur == null || typeof cur !== 'object') return undefined;
    cur = cur[part];
  }
  return cur;
}

/** Dot-path writer. Array indexes are numeric parts; `-` appends when create is on. */
export function setPath(obj, dotted, value, options = {}) {
  const parts = partsOf(dotted);
  if (!parts.length) throw new Error('property path is empty');
  const create = options.create === true;
  let cur = obj;
  for (let i = 0; i < parts.length - 1; i += 1) {
    const part = parts[i];
    if (FORBIDDEN.has(part)) throw new Error(`forbidden property: ${part}`);
    if (cur == null || typeof cur !== 'object') throw new Error(`property path not found: ${dotted}`);
    if (!(part in cur)) {
      if (!create) throw new Error(`property path not found: ${dotted}`);
      const next = parts[i + 1];
      cur[part] = next === '-' || /^\d+$/.test(next) ? [] : {};
    }
    cur = cur[part];
  }
  const last = parts[parts.length - 1];
  if (FORBIDDEN.has(last)) throw new Error(`forbidden property: ${last}`);
  if (Array.isArray(cur) && last === '-') {
    cur.push(value);
    return;
  }
  if (!create && (cur == null || typeof cur !== 'object' || !(last in cur))) {
    throw new Error(`property not found: ${dotted}`);
  }
  if (cur == null || typeof cur !== 'object') throw new Error(`property path not found: ${dotted}`);
  cur[last] = value;
}

export function deletePath(obj, dotted) {
  const parts = partsOf(dotted);
  if (!parts.length) return undefined;
  let cur = obj;
  for (let i = 0; i < parts.length - 1; i += 1) {
    const part = parts[i];
    if (cur == null || typeof cur !== 'object' || !(part in cur)) return undefined;
    cur = cur[part];
  }
  const last = parts[parts.length - 1];
  if (cur == null || typeof cur !== 'object' || !(last in cur)) return undefined;
  const value = cur[last];
  if (Array.isArray(cur)) cur.splice(Number(last), 1);
  else delete cur[last];
  return value;
}
