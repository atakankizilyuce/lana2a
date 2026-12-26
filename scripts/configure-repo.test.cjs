const test = require('node:test');
const assert = require('node:assert/strict');
const { configure, cliPath } = require('./configure-repo.cjs');

test('selects a system GitHub CLI without searching the working directory or PATH', () => {
  assert.equal(cliPath('win32', () => true), 'C:\\Program Files\\GitHub CLI\\gh.exe');
  assert.equal(cliPath('darwin', () => true), '/opt/homebrew/bin/gh');
  assert.equal(cliPath('linux', () => true), '/usr/bin/gh');
  assert.throws(() => cliPath('linux', file => file === './gh'), /Install GitHub CLI/);
});

function fixture() {
  const repo = {
    full_name: 'atakankizilyuce/lana2a', permissions: { admin: true },
    default_branch: 'main', homepage: null, topics: ['existing'],
  };
  const rules = [];
  const writes = [];
  function api(method, path, data) {
    if (method === 'GET') {
      if (!path) return repo;
      if (path === '/rulesets?per_page=100') return rules;
      return rules.find(item => path === '/rulesets/' + item.id);
    }
    writes.push([method, path]);
    if (path === '/rulesets') rules.push({ ...structuredClone(data), id: rules.length + 1 });
    else if (path === '/topics') repo.topics = data.names;
    else Object.assign(repo, data);
  }
  return { repo, rules, writes, api };
}

test('preview is read-only and apply preserves existing topics and accepts reordered checks', () => {
  const { repo, rules, writes, api } = fixture();
  assert.equal(JSON.parse(configure([], api)).length, 4);
  assert.equal(writes.length, 0);
  configure(['--apply'], api);
  assert.equal(repo.homepage, 'https://atakankizilyuce.github.io/lana2a/');
  assert.ok(['existing', 'lan', 'codex-cli', 'claude-code', 'mcp-server'].every(t => repo.topics.includes(t)));
  const [base, approval] = rules;
  assert.deepEqual(base.conditions.ref_name, { include: ['refs/heads/main'], exclude: [] });
  assert.deepEqual(base.bypass_actors, []);
  assert.deepEqual(base.rules.map(rule => rule.type), ['deletion', 'non_fast_forward', 'pull_request', 'required_status_checks']);
  const checks = base.rules.at(-1).parameters.required_status_checks;
  assert.ok(checks.every(check => check.integration_id === 15368));
  assert.ok(checks.some(check => check.context === 'Owner review'));
  assert.equal(approval.rules[0].parameters.require_code_owner_review, true);
  assert.equal(approval.bypass_actors[0].bypass_mode, 'pull_request');
  checks.reverse();
  configure(['--apply'], api);
  assert.equal(writes.length, 4);
});

test('refuses conflicting metadata, insufficient access and unknown options before writing', () => {
  for (const props of [{ homepage: 'https://example.org' }, { permissions: {} },
    { default_branch: 'other' }, { topics: ['one','two','three','four','five'] }]) {
    const { repo, api, writes } = fixture();
    Object.assign(repo, props);
    assert.throws(() => configure(['--apply'], api));
    assert.equal(writes.length, 0);
  }
  assert.throws(() => configure(['--force'], fixture().api), /Usage/);
});

test('does not overwrite altered rules or claim success if GitHub ignores changes', () => {
  const { rules, writes, api } = fixture();
  configure(['--apply'], api);
  rules[0].enforcement = 'disabled';
  assert.throws(() => configure(['--apply'], api), /existing ruleset/);
  assert.equal(writes.length, 4);
  const read = fixture().api;
  assert.throws(() => configure(['--apply'], (method, path) => {
    if (method === 'GET') return read(method, path);
  }), /could not be verified/);
});
