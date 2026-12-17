'use strict';

const fs = require('fs');
const path = require('path');

const CONFIG = path.join('.devcontainer', 'orbstack', 'orbstack.json');

/** Returns the devcontainer-orbstack cache root. */
function cacheRoot(env, home) {
  return env.DCO_CACHE_DIR || path.join(home, '.cache', 'devcontainer-orbstack');
}

/** Reads index.json, which maps workspace paths to machine names. */
function readIndex(root) {
  try {
    const idx = JSON.parse(fs.readFileSync(path.join(root, 'index.json'), 'utf8'));
    return idx && typeof idx === 'object' ? idx : {};
  } catch (_) {
    return {};
  }
}

function realpath(p) {
  try {
    return fs.realpathSync(p);
  } catch (_) {
    return p;
  }
}

/**
 * Finds the machine for the open folders: the longest workspace path in
 * index.json that equals or contains one of them.
 */
function findMachine(root, folders) {
  const idx = readIndex(root);
  let best = null;
  for (const folder of folders) {
    const real = realpath(folder);
    for (const [workspace, machine] of Object.entries(idx)) {
      if (real !== workspace && !real.startsWith(workspace + path.sep)) {
        continue;
      }
      if (!best || workspace.length > best.workspace.length) {
        best = { workspace, machine, folder };
      }
    }
  }
  if (!best) {
    return null;
  }
  best.bin = path.join(root, best.machine, 'bin');
  if (!fs.existsSync(best.bin)) {
    return null;
  }
  return best;
}

/** Returns the first folder that has an OrbStack config but no machine yet. */
function findUnsetFolder(folders) {
  return folders.find((f) => fs.existsSync(path.join(f, CONFIG))) || null;
}

/** Puts bin first on a PATH string, removing any other copy of it. */
function prependPath(bin, current) {
  const rest = (current || '').split(path.delimiter).filter((p) => p && p !== bin);
  return [bin, ...rest].join(path.delimiter);
}

/**
 * Returns the paths of folders on this Mac. A Remote-SSH window's folders have
 * the same paths but live in the machine, where the shims don't exist.
 */
function localFolders(workspaceFolders) {
  return (workspaceFolders || []).filter((f) => f.uri.scheme === 'file').map((f) => f.uri.fsPath);
}

/** Reports whether a workspace's machine is isolated from macOS. */
function isIsolated(root, workspace) {
  try {
    const store = JSON.parse(fs.readFileSync(path.join(root, 'isolation.json'), 'utf8'));
    return Boolean(store[workspace] && store[workspace].isolated);
  } catch (_) {
    return false;
  }
}

const EDITORS = { vscode: 'code', 'vscode-insiders': 'code', cursor: 'cursor', windsurf: 'windsurf', vscodium: 'codium' };

/** Returns the devcontainer-orbstack --editor name for an editor's URI scheme. */
function editorName(uriScheme) {
  return EDITORS[uriScheme] || null;
}

/** Quotes s as a shell word. */
function quote(s) {
  return `'${s.replace(/'/g, "'\\''")}'`;
}

module.exports = {
  CONFIG,
  cacheRoot,
  readIndex,
  findMachine,
  findUnsetFolder,
  prependPath,
  localFolders,
  isIsolated,
  editorName,
  quote,
};
