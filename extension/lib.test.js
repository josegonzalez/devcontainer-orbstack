'use strict';

const assert = require('node:assert');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');
const lib = require('./lib');

function tmp() {
  return fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'dco-ext-')));
}

test('cacheRoot honors DCO_CACHE_DIR', () => {
  assert.strictEqual(lib.cacheRoot({}, '/Users/me'), '/Users/me/.cache/devcontainer-orbstack');
  assert.strictEqual(lib.cacheRoot({ DCO_CACHE_DIR: '/c' }, '/Users/me'), '/c');
});

test('findMachine picks the longest matching workspace with a bin dir', () => {
  const root = tmp();
  const src = tmp();
  const outer = path.join(src, 'outer');
  const inner = path.join(outer, 'inner');
  fs.mkdirSync(path.join(inner, 'sub'), { recursive: true });
  fs.mkdirSync(path.join(root, 'dco-outer-111111', 'bin'), { recursive: true });
  fs.mkdirSync(path.join(root, 'dco-inner-222222', 'bin'), { recursive: true });
  fs.writeFileSync(path.join(root, 'index.json'), JSON.stringify({
    [outer]: 'dco-outer-111111',
    [inner]: 'dco-inner-222222',
    [path.join(src, 'nobin')]: 'dco-nobin-333333',
  }));

  assert.strictEqual(lib.findMachine(root, [outer]).machine, 'dco-outer-111111');
  assert.strictEqual(lib.findMachine(root, [path.join(inner, 'sub')]).machine, 'dco-inner-222222');
  assert.strictEqual(lib.findMachine(root, [path.join(src, 'outer2')]), null);
  assert.strictEqual(lib.findMachine(root, [path.join(src, 'nobin')]), null);
  assert.strictEqual(lib.findMachine(tmp(), [outer]), null);

  const link = path.join(tmp(), 'link');
  fs.symlinkSync(outer, link);
  assert.strictEqual(lib.findMachine(root, [link]).machine, 'dco-outer-111111');
});

test('findUnsetFolder finds folders with an OrbStack config', () => {
  const ws = tmp();
  assert.strictEqual(lib.findUnsetFolder([ws]), null);
  fs.mkdirSync(path.join(ws, '.devcontainer', 'orbstack'), { recursive: true });
  fs.writeFileSync(path.join(ws, lib.CONFIG), '{}');
  assert.strictEqual(lib.findUnsetFolder([tmp(), ws]), ws);
});

test('prependPath puts bin first without duplicates', () => {
  assert.strictEqual(lib.prependPath('/b', '/usr/bin:/b:/bin'), '/b:/usr/bin:/bin');
  assert.strictEqual(lib.prependPath('/b', ''), '/b');
});

test('localFolders ignores folders in a remote window', () => {
  const folder = (scheme, fsPath) => ({ uri: { scheme, fsPath } });
  assert.deepStrictEqual(lib.localFolders([folder('vscode-remote', '/Users/me/a'), folder('file', '/Users/me/b')]), ['/Users/me/b']);
  assert.deepStrictEqual(lib.localFolders(undefined), []);
});

test('isIsolated reads isolation.json', () => {
  const root = tmp();
  assert.strictEqual(lib.isIsolated(root, '/a'), false);
  fs.writeFileSync(path.join(root, 'isolation.json'), JSON.stringify({ '/a': { isolated: true }, '/b': { isolated: false } }));
  assert.strictEqual(lib.isIsolated(root, '/a'), true);
  assert.strictEqual(lib.isIsolated(root, '/b'), false);
  assert.strictEqual(lib.isIsolated(root, '/c'), false);
});

test('editorName maps URI schemes to --editor names', () => {
  assert.strictEqual(lib.editorName('vscode'), 'code');
  assert.strictEqual(lib.editorName('vscodium'), 'codium');
  assert.strictEqual(lib.editorName('other'), null);
});

test('quote makes one shell word', () => {
  assert.strictEqual(lib.quote("/a b/it's"), "'/a b/it'\\''s'");
});
