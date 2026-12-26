const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const os = require('node:os');
const { execFileSync } = require('node:child_process');
const { main, install, privateDir, buildEnv, toolchain, downloadGo } = require('./bootstrap.cjs');

function temp(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'lana setup '));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function mockDownload(t, implementation) {
  // Node 22.0 exposes fetch as a lazy getter until the first access.
  assert.equal(typeof globalThis.fetch, 'function');
  return t.mock.method(globalThis, 'fetch', implementation);
}

test('rejects unknown targets before touching the profile', async () => {
  assert.equal(await main(['--help']), 0);
  assert.equal(await main(['other']), 1);
});

test('filters project shim directories and inherited Go build overrides', async t => {
  const dir = temp(t);
  const env = buildEnv({ PATH: ['', '.', 'bin', path.join(dir, 'node_modules', '.bin'), dir].join(path.delimiter),
    GOFLAGS: '-buildmode=plugin', GOROOT: 'other', GOTOOLCHAIN: 'auto' });
  assert.equal(env.PATH, dir);
  assert.equal(env.GOFLAGS, '');
  assert.equal(env.GOROOT, '');
  assert.equal(env.GOTOOLCHAIN, 'local');
  // A different program named go must not prevent the fallback.
  fs.mkdirSync(path.join(dir, process.platform === 'win32' ? 'go.exe' : 'go'));
  if (!process.stdin.isTTY) await assert.rejects(toolchain(dir, env), /Install Go/);
});

test('rejects failed downloads and incorrect checksums before extraction', async t => {
  const dir = temp(t);
  const fetch = mockDownload(t, async () => new Response('', { status: 404 }));
  await assert.rejects(downloadGo(dir, 'linux-amd64', {}), /HTTP 404/);
  fetch.mock.mockImplementation(async () => new Response('invalid archive'));
  await assert.rejects(downloadGo(dir, 'linux-amd64', {}), /checksum mismatch/);
  assert.equal(fs.existsSync(path.join(dir, 'go')), false);
});

test('respects proxy opt-out and restores proxy state after each Go request', async t => {
  const dir = temp(t);
  const env = { HTTPS_PROXY: 'http://proxy.invalid', NO_PROXY: 'localhost' };
  const restore = t.mock.fn();
  const previous = http.setGlobalProxyFromEnv;
  const enable = t.mock.fn(() => restore);
  http.setGlobalProxyFromEnv = enable;
  t.after(() => {
    if (previous) http.setGlobalProxyFromEnv = previous;
    else delete http.setGlobalProxyFromEnv;
  });
  const fetch = mockDownload(t, async () => new Response('', { status: 404 }));
  await assert.rejects(downloadGo(dir, 'linux-amd64', { ...env, NODE_USE_ENV_PROXY: '0' }), /HTTP 404/);
  assert.equal(enable.mock.callCount(), 0);
  await assert.rejects(downloadGo(dir, 'linux-amd64', env), /HTTP 404/);
  assert.equal(enable.mock.calls[0].arguments[0], env);
  assert.equal(restore.mock.callCount(), 1);
  fetch.mock.mockImplementation(async () => { throw new Error('network unavailable'); });
  await assert.rejects(downloadGo(dir, 'linux-amd64', { https_proxy: env.HTTPS_PROXY }), /install Go 1.26/);
  assert.equal(restore.mock.callCount(), 2);
});

test('reports a safe recovery path without printing proxy details', async t => {
  const dir = temp(t);
  const env = { HTTPS_PROXY: 'http://proxy.invalid' };
  mockDownload(t, async () => { throw new Error('failed at ' + env.HTTPS_PROXY); });
  await assert.rejects(downloadGo(dir, 'linux-amd64', env), error => {
    assert.match(error.message, /proxy settings or install Go 1\.26/);
    assert.doesNotMatch(error.message, /proxy\.invalid/);
    return true;
  });
  assert.deepEqual(fs.readdirSync(dir), []);
});

test('refuses file, link and writable directory substitutions', t => {
  const dir = temp(t);
  fs.writeFileSync(path.join(dir, 'file'), '');
  assert.throws(() => privateDir(dir, 'file'), /Unsafe/);
  if (process.platform === 'win32') return;
  fs.symlinkSync(dir, path.join(dir, 'link'));
  assert.throws(() => privateDir(dir, 'link'), /Unsafe/);
  fs.chmodSync(privateDir(dir, 'bin'), 0o770);
  assert.throws(() => privateDir(dir, 'bin'), /Unsafe/);
});

test('updates only recognized installations', t => {
  const dir = temp(t);
  const dest = path.join(dir, 'installed');
  const staged = path.join(dir, 'staged');
  for (const version of ['first', 'second']) {
    fs.writeFileSync(staged, version);
    install(staged, dest);
    assert.equal(fs.readFileSync(dest, 'utf8'), version);
  }
  fs.writeFileSync(dest, 'unknown');
  assert.throws(() => install(staged, dest), /unrecognized/);
  fs.unlinkSync(dest + '.sha256');
  assert.throws(() => install(staged, dest), /unrecognized/);
  fs.mkdirSync(dest + '.sha256');
  assert.throws(() => install(staged, dest), /Invalid installation/);
  assert.equal(fs.readFileSync(dest, 'utf8'), 'unknown');
});

test('builds a real CLI in a private home without creating a live profile', async t => {
  const dir = temp(t);
  const bin = path.join(dir, '.lana2a', 'bin');
  const exe = path.join(bin, process.platform === 'win32' ? 'lana2a.exe' : 'lana2a');
  const go = await toolchain(dir, buildEnv(process.env));
  const settings = JSON.parse(execFileSync(go, ['env', '-json', 'GOCACHE', 'GOMODCACHE', 'GOPATH']));
  const env = { ...process.env, ...settings, HOME: dir, USERPROFILE: dir, APPDATA: dir, XDG_CONFIG_HOME: dir };
  execFileSync(process.execPath, [require.resolve('./bootstrap.cjs'), 'profile', '--help'], { env });
  assert.match(execFileSync(exe, ['version'], { encoding: 'utf8' }), /^v\d+\./);
  assert.equal(fs.readdirSync(bin).length, 2);
  assert.equal(fs.existsSync(path.join(dir, 'lana2a', 'state.vault')), false);
});
