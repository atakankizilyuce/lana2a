const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawnSync } = require('node:child_process');
const { test } = require('node:test');
const { manifest } = require('../plugins/lana2a/launcher.cjs');

function fixture(t, client) {
  const config = require(`../plugins/lana2a/${client}.json`);
  assert.deepEqual(config, manifest(client), 'Regenerate with node plugins/lana2a/launcher.cjs');
  const server = config.mcpServers.lana2a;
  assert.equal(server.command, 'node');
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'lana2a home '));
  t.after(() => fs.rmSync(home, { recursive: true, force: true }));
  const cwd = path.join(home, 'my project');
  const bin = path.join(home, '.lana2a', 'bin');
  fs.mkdirSync(cwd);
  fs.mkdirSync(bin, { recursive: true, mode: 0o700 });
  const exe = path.join(bin, process.platform === 'win32' ? 'lana2a.exe' : 'lana2a');
  const source = require.resolve('../plugins/lana2a/launcher.cjs');
  const run = (direct = false) => spawnSync(process.execPath, direct
    ? ['--eval', 'require(process.argv[1]).launch(process.argv[2])', source, client]
    : server.args, {
    cwd, input: 'hello', encoding: 'utf8', timeout: 5000,
    env: { NODE_V8_COVERAGE: process.env.NODE_V8_COVERAGE, HOME: home, USERPROFILE: home, PATH: cwd, SystemRoot: process.env.SystemRoot },
  });
  return { cwd, exe, run };
}

for (const client of ['codex', 'claude']) {
  test(`${client} preserves the client selector, project, stdio and exit status`, t => {
    const { cwd, exe, run } = fixture(t, client);
    // A private Node copy stands in for the executable. Its first argument
    // must be "mcp", so it runs the test program in the current project.
    fs.copyFileSync(process.execPath, exe);
    fs.chmodSync(exe, 0o700);
    fs.writeFileSync(path.join(cwd, 'mcp'), `
      process.stdout.write(process.argv[2] + ':' + require('node:fs').readFileSync(0));
      process.exitCode = 17;
    `);
    for (const direct of [false, true]) {
      const result = run(direct);
      assert.equal(result.status, 17, result.stderr);
      assert.equal(result.stdout, client + ':hello');
    }
  });

  test(`${client} rejects missing and redirected installations`, t => {
    const { cwd, exe, run } = fixture(t, client);
    fs.writeFileSync(path.join(cwd, path.basename(exe)), '', { mode: 0o700 });
    assert.equal(run(true).status, 1);
    const missing = run();
    assert.equal(missing.status, 1);
    assert.equal(missing.stdout, '');
    assert.match(missing.stderr, /setup profile/);
    if (process.platform === 'win32') return;
    fs.symlinkSync(process.execPath, exe);
    assert.match(run().stderr, /unsafe LANA2A/);
    fs.unlinkSync(exe);
    fs.writeFileSync(exe, '');
    fs.chmodSync(exe, 0o720);
    assert.match(run().stderr, /unsafe LANA2A/);
  });
}
