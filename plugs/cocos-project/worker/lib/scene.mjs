import fs from 'node:fs';
import path from 'node:path';
import { createMeta } from './meta.mjs';
import { backupFiles, readJsonFile, serializeLike, writeTextSafe } from './io.mjs';
import { generateLocalId } from './uuid.mjs';

const LAYER_2D = 33554432;

function vec3(x = 0, y = 0, z = 0) {
  return { __type__: 'cc.Vec3', x, y, z };
}

function quat() {
  return { __type__: 'cc.Quat', x: 0, y: 0, z: 0, w: 1 };
}

function newRootNode(name, layer) {
  return {
    __type__: 'cc.Node',
    _name: name,
    _objFlags: 0,
    __editorExtras__: {},
    _parent: { __id__: 1 },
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
    _id: generateLocalId(),
  };
}

export function createScene(projectRoot, out, options = {}) {
  const target = path.resolve(out);
  if (fs.existsSync(target) && !options.force) throw new Error(`file already exists: ${target}`);
  const name = options.name || path.basename(target, '.scene');
  const layer = options.layer ?? LAYER_2D;
  const doc = [
    {
      __type__: 'cc.SceneAsset',
      _name: name,
      _objFlags: 0,
      __editorExtras__: {},
      scene: { __id__: 1 },
    },
    {
      __type__: 'cc.Scene',
      _name: name,
      _objFlags: 0,
      __editorExtras__: {},
      _parent: null,
      _children: [{ __id__: 2 }],
      _active: true,
      _components: [],
      _prefab: null,
      _lpos: vec3(),
      _lrot: quat(),
      _lscale: vec3(1, 1, 1),
      _mobility: 0,
      _layer: layer,
      _euler: vec3(),
      _id: generateLocalId(),
      autoReleaseAssets: false,
    },
    newRootNode(name, layer),
  ];
  const text = `${JSON.stringify(doc, null, 2)}\n`;
  if (fs.existsSync(`${target}.meta`)) backupFiles([`${target}.meta`], projectRoot, 'scene-create');
  const write = writeTextSafe(target, text, { projectRoot, force: options.force === true });
  const meta = createMeta(projectRoot, target, 'scene', {});
  return { file: target, meta: `${target}.meta`, uuid: meta.uuid, name, backup: write.backup };
}

export function copyScene(projectRoot, from, to, options = {}) {
  const source = path.resolve(from);
  const target = path.resolve(to);
  if (!source.endsWith('.scene')) throw new Error('source is not a .scene file');
  if (fs.existsSync(target) && !options.force) throw new Error(`file already exists: ${target}`);
  const { data, text } = readJsonFile(source);
  if (!Array.isArray(data) || data[0]?.__type__ !== 'cc.SceneAsset') {
    throw new Error(`not a Cocos scene: ${source}`);
  }
  const copy = structuredClone(data);
  const name = options.name || path.basename(target, '.scene');
  copy[0]._name = name;
  const sceneId = copy[0]?.scene?.__id__;
  if (copy[sceneId]?.__type__ === 'cc.Scene') copy[sceneId]._name = name;
  const write = writeTextSafe(target, serializeLike(text, copy), {
    projectRoot,
    force: options.force === true,
  });
  if (fs.existsSync(`${target}.meta`)) backupFiles([`${target}.meta`], projectRoot, 'scene-copy');
  const meta = createMeta(projectRoot, target, 'scene', {});
  return { file: target, from: source, to: target, meta: `${target}.meta`, uuid: meta.uuid, name, backup: write.backup };
}

export function renameScene(projectRoot, from, to, options = {}) {
  const source = path.resolve(from);
  const target = path.resolve(to);
  if (!fs.existsSync(source)) throw new Error(`file not found: ${source}`);
  if (fs.existsSync(target) && !options.force) throw new Error(`file already exists: ${target}`);
  if (fs.existsSync(target)) backupFiles([target], projectRoot, 'scene-rename');
  if (fs.existsSync(`${target}.meta`)) backupFiles([`${target}.meta`], projectRoot, 'scene-rename');
  if (fs.existsSync(target)) fs.rmSync(target, { force: true });
  fs.mkdirSync(path.dirname(target), { recursive: true });
  const sourceMeta = `${source}.meta`;
  const targetMeta = `${target}.meta`;
  fs.renameSync(source, target);
  if (fs.existsSync(sourceMeta)) {
    if (fs.existsSync(targetMeta)) fs.rmSync(targetMeta, { force: true });
    fs.renameSync(sourceMeta, targetMeta);
  }
  if (options.name) {
    const { data, text } = readJsonFile(target);
    const sceneId = data[0]?.scene?.__id__;
    data[0]._name = options.name;
    if (data[sceneId]?.__type__ === 'cc.Scene') data[sceneId]._name = options.name;
    writeTextSafe(target, serializeLike(text, data), { projectRoot });
  }
  return {
    file: target,
    from: source,
    to: target,
    meta: targetMeta,
    metaFrom: sourceMeta,
    metaTo: targetMeta,
    name: options.name ?? path.basename(target, '.scene'),
  };
}
