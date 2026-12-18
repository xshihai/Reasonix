import { diffJson, readJsonFile, serializeLike, writeTextSafe } from './io.mjs';
import { getPath, setPath } from './jsonpath.mjs';

/** Reads any JSON asset, optionally only one dot-path. */
export function assetGet(file, options = {}) {
  const { data, text, fingerprint } = readJsonFile(file);
  const value = options.prop ? getPath(data, options.prop) : data;
  return {
    file,
    bytes: Buffer.byteLength(text),
    found: options.prop ? value !== undefined : true,
    value,
  };
}

/** Dot-path writer for `.anim`, `.mtl` and other JSON assets. */
export function assetSet(file, options = {}) {
  const { data, text, fingerprint } = readJsonFile(file);
  const before = structuredClone(data);
  setPath(data, options.prop, options.value, { create: options.create === true });
  const diff = diffJson(before, data, { maxChanges: options.maxChanges ?? 200 });
  let write = null;
  if (options.apply) {
    write = writeTextSafe(file, serializeLike(text, data), {
      projectRoot: options.projectRoot,
      fingerprint,
      force: options.force === true,
    });
  }
  return {
    file,
    prop: options.prop,
    applied: options.apply === true,
    backup: write?.backup ?? null,
    diff,
  };
}
