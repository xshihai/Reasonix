import { randomUUID } from 'node:crypto';

const BASE64 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';

export function uuidV4() {
  return randomUUID();
}

/**
 * Cocos keeps the first `head` hex digits and packs every following 3 hex digits into
 * 2 base64 chars. `min` (head=2) yields the 22-char form used by fileId and node _id;
 * head=5 yields the 23-char form.
 */
export function compressUuid(uuid, min = true) {
  const hex = String(uuid).replace(/-/g, '');
  if (!/^[0-9a-fA-F]{32}$/.test(hex)) return String(uuid);
  const head = min ? 2 : 5;
  let out = hex.slice(0, head);
  for (let i = head; i < hex.length; i += 3) {
    const a = parseInt(hex[i], 16);
    const b = parseInt(hex[i + 1], 16);
    const c = parseInt(hex[i + 2], 16);
    out += BASE64[(a << 2) | (b >> 2)];
    out += BASE64[((b & 3) << 4) | c];
  }
  return out;
}

export function generateCompressed(min = true) {
  return compressUuid(uuidV4(), min);
}

/** Node _id and prefab fileId share the same 22-char compressed shape. */
export function generateLocalId() {
  return generateCompressed(true);
}
