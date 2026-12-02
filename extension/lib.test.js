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
