// Maintainer-only settings for the upstream repository. No installer imports this file.
const { execFileSync } = require('node:child_process');
const { existsSync } = require('node:fs');

const repo = 'atakankizilyuce/lana2a';
const homepage = 'https://atakankizilyuce.github.io/lana2a/';
const topics = [
  'ai-agents', 'agent-to-agent', 'agent-communication', 'coding-agents',
  'codex-cli', 'openai-codex', 'claude-code', 'mcp', 'mcp-server',
  'model-context-protocol', 'lan', 'peer-to-peer', 'end-to-end-encryption',
  'secure-messaging', 'human-in-the-loop', 'golang',
];
const checks = [
  'Branch and issue', 'Owner review', 'verify', 'docker', 'scan',
  'native (ubuntu-latest)', 'native (macos-latest)', 'native (windows-latest)',
];
const branch = {
  target: 'branch', enforcement: 'active',
  conditions: { ref_name: { include: ['refs/heads/main'], exclude: [] } },
};
function pullRequest(approvals) {
  return {
    type: 'pull_request',
    parameters: {
      required_approving_review_count: approvals,
      require_code_owner_review: approvals > 0,
      dismiss_stale_reviews_on_push: true,
      require_last_push_approval: false,
      required_review_thread_resolution: true,
      allowed_merge_methods: ['merge', 'squash', 'rebase'],
    },
  };
}
const rulesets = [
  {
    ...branch, name: 'Main branch checks', bypass_actors: [],
    rules: [
      { type: 'deletion' }, { type: 'non_fast_forward' }, pullRequest(0),
      {
        type: 'required_status_checks',
        parameters: {
          strict_required_status_checks_policy: true,
          do_not_enforce_on_create: false,
          required_status_checks: checks.map(context => ({ context, integration_id: 15368 })),
        },
      },
    ],
  },
  {
    ...branch, name: 'Main code owner approval',
    // GitHub repository role 5 is admin. Only this review rule can be bypassed on a PR.
    bypass_actors: [{ actor_type: 'RepositoryRole', actor_id: 5, bypass_mode: 'pull_request' }],
    rules: [pullRequest(1)],
  },
  require('../.github/rulesets/main-codeql.json'),
];

function cliPath(platform, exists) {
  const paths = {
    win32: [String.raw`C:\Program Files\GitHub CLI\gh.exe`],
    darwin: ['/opt/homebrew/bin/gh', '/usr/local/bin/gh'],
    linux: ['/usr/bin/gh', '/usr/local/bin/gh'],
  };
  const executable = paths[platform]?.find(exists);
  if (!executable) throw new Error('Install GitHub CLI in a standard system directory.');
  return executable;
}

function github(method, path, data) {
  const args = ['api', '--hostname', 'github.com', '--method', method, 'repos/' + repo + path];
  if (data) args.push('--input', '-');
  return JSON.parse(execFileSync(cliPath(process.platform, existsSync), args, {
    encoding: 'utf8', input: JSON.stringify(data), stdio: ['pipe', 'pipe', 'inherit'],
  }));
}

// GitHub adds IDs and may reorder lists. Never overwrite an existing policy.
function matches(actual, expected) {
  if (Array.isArray(expected)) {
    return Array.isArray(actual) && actual.length === expected.length &&
      expected.every(item => actual.some(value => matches(value, item)));
  }
  if (expected && typeof expected === 'object') {
    return Object.keys(expected).every(key => matches(actual?.[key], expected[key]));
  }
  return actual === expected;
}

function plan(api) {
  const current = api('GET', '');
  if (current.full_name !== repo || !current.permissions?.admin || current.default_branch !== 'main') {
    throw new Error('Expected an upstream administrator and main as the default branch.');
  }
  if (current.homepage && current.homepage !== homepage) throw new Error('Review the existing homepage.');
  const names = [...new Set([...current.topics, ...topics])];
  if (names.length > 20) throw new Error('Review existing topics before exceeding the GitHub limit.');
  const changes = [];
  const existing = api('GET', '/rulesets?per_page=100');
  if (existing.length >= 100) throw new Error('Review the full list of rulesets first.');
  for (const template of rulesets) {
    const found = existing.find(item => item.name === template.name);
    if (!found) {
      changes.push(['POST', '/rulesets', template]);
    } else if (!matches(api('GET', '/rulesets/' + found.id), template)) {
      throw new Error('Review the existing ruleset: ' + found.name);
    }
  }
  if (!current.homepage) changes.push(['PATCH', '', { homepage }]);
  if (names.length !== current.topics.length) changes.push(['PUT', '/topics', { names }]);
  return changes;
}

function configure(args, api = github) {
  if (args.length > 1 || (args.length && args[0] !== '--apply')) {
    throw new Error('Usage: node scripts/configure-repo.cjs [--apply]');
  }
  const changes = plan(api);
  if (!args.length) return JSON.stringify(changes, null, 2);
  for (const change of changes) api(...change);
  if (plan(api).length) throw new Error('GitHub settings could not be verified.');
  return 'Verified main protection, homepage and topics for ' + repo;
}

module.exports = { configure, cliPath };
if (require.main === module) {
  try {
    console.log(configure(process.argv.slice(2)));
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
