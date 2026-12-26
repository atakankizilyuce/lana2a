'use strict';

const assert = require('node:assert/strict');
const { execFileSync, spawnSync } = require('node:child_process');
const { createHash } = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

// Changing HOME does not isolate the OS credential store. Only use disposable VMs.
assert.equal(process.env.GITHUB_ACTIONS, 'true');
assert.equal(process.env.LANA2A_RUNNER_ENVIRONMENT, 'github-hosted');
assert.ok(['darwin', 'win32'].includes(process.platform));

const run = (cmd, ...args) => execFileSync(cmd, args, { encoding: 'utf8' });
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

function install() {
  // Choose the first eligible adapter. Never start discovery or the MCP server.
  const result = spawnSync(process.execPath, ['scripts/bootstrap.cjs', 'codex', '--name', 'smoke'],
    { input: '1\n', encoding: 'utf8' });
  if (result.error) throw result.error;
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

try {
  assert.match(install(), /Registered LANA2A for codex/);
  const digest = createHash('sha256').update(fs.readFileSync(binary)).digest('hex');
  assert.equal(read(binary + '.sha256'), digest);
  const registration = read(config);
  assert.equal(registration.split('[mcp_servers.lana2a]').length, 2);
  assert.ok(registration.includes("command = '" + binary + "'"));
  assert.ok(registration.includes("args = ['mcp', 'codex']"));

  // Separate processes must unlock the same vault and retain a non-default setting.
  const status = cli('status');
  assert.match(status, /^@smoke on .+\r?\nFingerprint [a-f0-9]{64}$/m);
  assert.ok(status.includes('Profile ' + profile + '\n'));
  assert.match(status, /^TTL 24h0m0s$/m);
  assert.ok(fs.statSync(path.join(profile, 'state.vault')).size > 0);
  cli('ttl', '1h');
  assert.match(run(process.execPath, 'scripts/bootstrap.cjs', 'codex'), /Reusing @smoke on /);
  assert.equal(read(config), registration);
  assert.equal(cli('status'), status.replace('TTL 24h0m0s', 'TTL 1h0m0s'));
  console.log('Native keyring, profile identity, TTL and Codex registration survived reinstall.');
} finally {
  fs.rmSync(home, { recursive: true, force: true, maxRetries: 3 });
}
