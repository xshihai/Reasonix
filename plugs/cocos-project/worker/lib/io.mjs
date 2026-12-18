import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export function sha1(text) {
  return crypto.createHash('sha1').update(text).digest('hex');
}

export function fingerprintOf(file) {
  if (!fs.existsSync(file)) return null;
  const text = fs.readFileSync(file, 'utf8');
  const stat = fs.statSync(file);
  return { sha1: sha1(text), size: stat.size, mtimeMs: stat.mtimeMs };
}

export function findProjectRoot(start) {
  let dir = path.resolve(start);
  if (fs.existsSync(dir) && fs.statSync(dir).isFile()) dir = path.dirname(dir);
  for (;;) {
    if (fs.existsSync(path.join(dir, 'project.json')) || fs.existsSync(path.join(dir, 'assets'))) {
      return dir;
    }
    const parent = path.dirname(dir);
    if (parent === dir) return path.dirname(path.resolve(start));
    dir = parent;
  }
}

export function backupRoot(projectRoot) {
  const key = sha1(path.resolve(projectRoot || '.')).slice(0, 16);
  return path.join(os.tmpdir(), 'cocos-project-backups', key);
}

function stamp() {
  return new Date().toISOString().replace(/[:.]/g, '-');
}

/**
 * Copies the given files below `<tmp>/cocos-project-backups/<project>/<stamp>/files`
 * and writes a manifest the restore command can replay.
 */
export function backupFiles(files, projectRoot, label = 'write') {
  const root = path.resolve(projectRoot || path.dirname(files[0] || '.'));
  const time = stamp();
  const dir = path.join(backupRoot(root), time);
  const entries = [];
  for (const file of files) {
    if (!file || !fs.existsSync(file)) continue;
    const absolute = path.resolve(file);
    const relative = path.relative(root, absolute);
    if (relative.startsWith('..') || path.isAbsolute(relative)) continue;
    const dest = path.join(dir, 'files', relative);
    fs.mkdirSync(path.dirname(dest), { recursive: true });
    fs.copyFileSync(absolute, dest);
    entries.push({ relative, originalPath: absolute, backupPath: dest });
  }
  if (!entries.length) return null;
  fs.writeFileSync(
    path.join(dir, 'manifest.json'),
    `${JSON.stringify({ time, root, label, entries }, null, 2)}\n`,
  );
  return { time, dir, entries };
}

export function listBackups(projectRoot) {
  const root = backupRoot(projectRoot);
  if (!fs.existsSync(root)) return [];
  const result = [];
  for (const name of fs.readdirSync(root)) {
    const dir = path.join(root, name);
    const manifest = path.join(dir, 'manifest.json');
    if (!fs.existsSync(manifest)) continue;
    try {
      const data = JSON.parse(fs.readFileSync(manifest, 'utf8'));
      result.push({
        time: data.time ?? name,
        dir,
        label: data.label ?? '',
        files: (data.entries ?? []).map((entry) => ({
          file: entry.originalPath,
          relative: entry.relative,
          backup: entry.backupPath,
        })),
      });
    } catch {
      // A damaged manifest is not a usable backup.
    }
  }
  return result.sort((a, b) => String(b.time).localeCompare(String(a.time)));
}

/**
 * Restores one backup by manifest directory or timestamp. When `file` is given only
 * that file is restored; otherwise every entry in the manifest is restored.
 */
export function restoreBackup(projectRoot, backup, file) {
  const root = backupRoot(projectRoot);
  let dir = backup;
  if (!path.isAbsolute(String(dir))) dir = path.join(root, String(backup));
  const manifest = path.join(dir, 'manifest.json');
  if (!fs.existsSync(manifest)) throw new Error(`backup not found: ${backup}`);
  const data = JSON.parse(fs.readFileSync(manifest, 'utf8'));
  const wanted = file ? path.resolve(file) : null;
  const restored = [];
  for (const entry of data.entries ?? []) {
    if (wanted && path.resolve(entry.originalPath) !== wanted) continue;
    if (!fs.existsSync(entry.backupPath)) continue;
    const current = fs.existsSync(entry.originalPath) ? fs.readFileSync(entry.originalPath, 'utf8') : null;
    if (current !== null) backupFiles([entry.originalPath], projectRoot, 'before-restore');
    fs.mkdirSync(path.dirname(entry.originalPath), { recursive: true });
    fs.copyFileSync(entry.backupPath, entry.originalPath);
    restored.push({ file: entry.originalPath, from: entry.backupPath });
  }
  return restored;
}

/**
 * Writes through a sibling temp file and rejects the write when the on-disk bytes
 * changed since `fingerprint` was captured.
 */
export function writeTextSafe(file, text, options = {}) {
  const { projectRoot, fingerprint, force = false, backup = true } = options;
  let backupInfo = null;
  if (fs.existsSync(file)) {
    if (fingerprint && !force) {
      const current = fs.readFileSync(file, 'utf8');
      if (fingerprint.sha1 && sha1(current) !== fingerprint.sha1) {
        throw new Error(
          `concurrent modification: ${file} changed after it was read; pass force=true to overwrite`,
        );
      }
    }
    if (backup) backupInfo = backupFiles([file], projectRoot, 'write');
  }
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const tmp = `${file}.tmp-${process.pid}-${Date.now()}`;
  fs.writeFileSync(tmp, text);
  try {
    fs.renameSync(tmp, file);
  } catch {
    fs.rmSync(tmp, { force: true });
    fs.writeFileSync(file, text);
  }
  return {
    backup: backupInfo?.entries?.[0]?.backupPath ?? null,
    backupTime: backupInfo?.time ?? null,
  };
}

export function readJsonFile(file) {
  const text = fs.readFileSync(file, 'utf8');
  return { text, data: JSON.parse(text), fingerprint: { sha1: sha1(text), size: Buffer.byteLength(text) } };
}

/** Keeps the original indentation and trailing newline when rewriting JSON. */
export function serializeLike(original, data) {
  const pretty = original.includes('\n');
  const text = pretty ? JSON.stringify(data, null, 2) : JSON.stringify(data);
  return original.endsWith('\n') ? `${text}\n` : text;
}

function isPlainObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

/** Produces JSON-Pointer style changes, bounded so a large structural edit cannot flood a reply. */
export function diffJson(before, after, options = {}) {
  const maxChanges = options.maxChanges ?? 500;
  const changes = [];
  let truncated = false;

  const walk = (a, b, pointer) => {
    if (changes.length >= maxChanges) {
      truncated = true;
      return;
    }
    if (a === b) return;
    if (Array.isArray(a) && Array.isArray(b)) {
      const length = Math.max(a.length, b.length);
      for (let i = 0; i < length; i += 1) {
        if (i >= a.length) changes.push({ path: `${pointer}/${i}`, kind: 'added', after: b[i] });
        else if (i >= b.length) changes.push({ path: `${pointer}/${i}`, kind: 'removed', before: a[i] });
        else walk(a[i], b[i], `${pointer}/${i}`);
        if (changes.length >= maxChanges) {
          truncated = true;
          return;
        }
      }
      return;
    }
    if (isPlainObject(a) && isPlainObject(b)) {
      const keys = new Set([...Object.keys(a), ...Object.keys(b)]);
      for (const key of keys) {
        const child = `${pointer}/${key.replaceAll('~', '~0').replaceAll('/', '~1')}`;
        if (!(key in a)) changes.push({ path: child, kind: 'added', after: b[key] });
        else if (!(key in b)) changes.push({ path: child, kind: 'removed', before: a[key] });
        else walk(a[key], b[key], child);
        if (changes.length >= maxChanges) {
          truncated = true;
          return;
        }
      }
      return;
    }
    changes.push({ path: pointer || '/', kind: 'changed', before: a, after: b });
  };

  walk(before, after, '');
  return { changes, truncated };
}

export function parseBool(value, fallback = false) {
  if (value === undefined || value === null) return fallback;
  if (typeof value === 'boolean') return value;
  if (typeof value === 'string') return value === 'true' || value === '1' || value === 'yes';
  return Boolean(value);
}
