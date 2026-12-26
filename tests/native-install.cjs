'use strict';

const assert = require('node:assert/strict');
const { execFileSync, spawnSync } = require('node:child_process');
const { createHash, randomBytes } = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

// Changing HOME does not isolate the OS credential store. Only use disposable VMs.
assert.equal(process.env.GITHUB_ACTIONS, 'true');
assert.equal(process.env.LANA2A_RUNNER_ENVIRONMENT, 'github-hosted');
assert.ok(['darwin', 'win32'].includes(process.platform));

const limits = { encoding: 'utf8', timeout: 90_000, killSignal: 'SIGKILL' };
const run = (cmd, ...args) => execFileSync(cmd, args, limits);
const cache = JSON.parse(run('go', 'env', '-json', 'GOCACHE', 'GOMODCACHE'));
const home = fs.mkdtempSync(path.join(process.env.RUNNER_TEMP, 'lana2a smoke-'));
Object.assign(process.env, cache, {
  HOME: home, USERPROFILE: home, APPDATA: path.join(home, 'AppData', 'Roaming'),
  LOCALAPPDATA: path.join(home, 'AppData', 'Local'), CODEX_HOME: path.join(home, '.codex'),
});

const windows = process.platform === 'win32';
const binary = path.join(home, '.lana2a', 'bin', windows ? 'lana2a.exe' : 'lana2a');
const config = path.join(process.env.CODEX_HOME, 'config.toml');
const profile = path.join(windows ? process.env.APPDATA : path.join(home, 'Library', 'Application Support'), 'lana2a');
const read = file => fs.readFileSync(file, 'utf8');
const cli = (...args) => run(binary, ...args);

// The default login keychain may prompt for an unlock on headless macOS.
function security(command, ...args) {
  const result = spawnSync('/usr/bin/security', [command, ...args], { ...limits, timeout: 15_000 });
  // Do not include arguments in errors. Some commands take the temporary password.
  if (result.error || result.status !== 0) {
    throw new Error('security ' + command + ' failed: ' + (result.error?.code || result.stderr));
  }
  return result.stdout.trim().split(/\r?\n/).filter(Boolean).map(line => line.trim().replace(/^"|"$/g, ''));
}

function useTemporaryKeychain() {
  console.log('Preparing an isolated macOS keychain.');
  const search = security('list-keychains', '-d', 'user');
  const [original] = search.length ? security('default-keychain', '-d', 'user') : [];
  const chain = path.join(home, 'smoke.keychain-db');
  const password = randomBytes(32).toString('hex');
  security('create-keychain', '-p', password, chain);
  const restore = () => {
    if (original) security('default-keychain', '-d', 'user', '-s', original);
    if (search.length) security('list-keychains', '-d', 'user', '-s', ...search);
    security('delete-keychain', chain);
  };
  try {
    security('list-keychains', '-d', 'user', '-s', chain);
    security('default-keychain', '-d', 'user', '-s', chain);
    security('unlock-keychain', '-p', password, chain);
    // A hosted runner cannot approve a GUI prompt. Seed a disposable key
    // readable by the same system utility used by go-keyring. The profile,
    // identity, encrypted vault and registration are still created by setup.
    console.log('Provisioning the test key in the isolated macOS keychain.');
    security('add-generic-password', '-s', 'lana2a', '-a', 'profile-v1',
      '-T', '/usr/bin/security', '-w', randomBytes(32).toString('hex'), chain);
    console.log('Checking noninteractive access to the disposable test key.');
    security('find-generic-password', '-s', 'lana2a', '-wa', 'profile-v1');
    return restore;
  } catch (error) {
    restore();
    throw error;
  }
}

function install() {
  // Choose the first eligible adapter. Never start discovery or the MCP server.
  const result = spawnSync(process.execPath, ['scripts/bootstrap.cjs', 'codex', '--name', 'smoke'],
    { ...limits, input: '1\n' });
  if (result.error) {
    console.error(result.stderr);
    console.error('Installed binary, created profile folder, saved vault, registered MCP:',
      [binary, profile, path.join(profile, 'state.vault'), config].map(file => fs.existsSync(file)));
    throw result.error;
  }
  if (result.status === 1 && result.stderr.includes('no eligible adapters, connect to a private IPv4 LAN')) {
    console.warn('::warning::No private multicast adapter. Testing init and setup reuse without automatic adapter selection.');
    const [adapter] = Object.keys(os.networkInterfaces());
    assert.ok(adapter);
    cli('init', '--name', 'smoke', '--interface', adapter);
    return cli('setup', 'codex');
  }
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /Created @smoke on /);
  return result.stdout;
}

let restore;
try {
  if (!windows) restore = useTemporaryKeychain();
  console.log('Building the CLI, creating a profile and registering Codex.');
  assert.match(install(), /Registered LANA2A for codex/);
  const digest = createHash('sha256').update(fs.readFileSync(binary)).digest('hex');
  assert.equal(read(binary + '.sha256'), digest);
  const registration = read(config);
  assert.equal(registration.split('[mcp_servers.lana2a]').length, 2);
  assert.ok(registration.includes("command = '" + binary + "'"));
  assert.ok(registration.includes("args = ['mcp', 'codex']"));

  // Separate processes must unlock the same vault and retain a non-default setting.
  console.log('Opening the vault with the native keyring and changing the TTL.');
  const status = cli('status');
  assert.match(status, /^@smoke on .+\r?\nFingerprint [a-f0-9]{64}$/m);
  assert.ok(status.includes('Profile ' + profile + '\n'));
  assert.match(status, /^TTL 24h0m0s$/m);
  assert.ok(fs.statSync(path.join(profile, 'state.vault')).size > 0);
  cli('ttl', '1h');
  console.log('Reinstalling and checking profile reuse.');
  assert.match(run(process.execPath, 'scripts/bootstrap.cjs', 'codex'), /Reusing @smoke on /);
  assert.equal(read(config), registration);
  assert.equal(cli('status'), status.replace('TTL 24h0m0s', 'TTL 1h0m0s'));
  console.log('Native keyring, profile identity, TTL and Codex registration survived reinstall.');
} finally {
  restore?.();
  fs.rmSync(home, { recursive: true, force: true, maxRetries: 3 });
}
