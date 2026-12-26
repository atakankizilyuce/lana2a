#!/usr/bin/env node
'use strict';
const fs = require('node:fs');
const http = require('node:http');
const os = require('node:os');
const path = require('node:path');
const { createHash } = require('node:crypto');
const { execFileSync, spawnSync } = require('node:child_process');
const { createInterface } = require('node:readline/promises');
const { pipeline } = require('node:stream/promises');

const root = path.resolve(__dirname, '..');
const windows = process.platform === 'win32';
const suffix = windows ? '.exe' : '';
const goVersion = 'go1.26.12';
// Official archives from https://go.dev/dl/ (verify every digest on updates).
const hashes = {
  'darwin-amd64': '2fe7122cfcb50fd1e41e804402900c9ff142bd00aa9e4ffaa0de4f0340b0b5e6',
  'darwin-arm64': '8b4ad658d0e26c675a8ea1577dd19720e0abaa71d1b74745fb780e271889674d',
  'linux-amd64': '625e6b3f7170876645a980a9c5813c1bba8b3182ba2d06f002b8dcbb599b9f1f',
  'linux-arm64': 'f9d17b1a3568a74cf5ff519f43de64dd6b90460fb0fc875324b3df8aba991428',
  'windows-amd64': '9c7ccefaccc9865cc5493fb02f6eddc053d45acbc6e86f30ab6c400613d7fcf4',
  'windows-arm64': 'c197d382c02a4f74f1d693fd055d8901d485457f8509c3ddd07a445635d86ef3',
};

function privateDir(parent, name) {
  const dir = path.join(parent, name);
  if (!fs.lstatSync(dir, { throwIfNoEntry: false })) fs.mkdirSync(dir, { mode: 0o700 });
  const info = fs.lstatSync(dir);
  if (!info.isDirectory() || (!windows && (info.uid !== process.getuid() || (info.mode & 0o022)))) {
    throw new Error('Unsafe installation directory: ' + dir);
  }
  return dir;
}

function buildEnv(env) {
  const paths = env.PATH.split(path.delimiter).filter(dir =>
    path.isAbsolute(dir) && !dir.split(path.sep).some(part => part.toLowerCase() === 'node_modules'));
  return { ...env, PATH: paths.join(path.delimiter), GOENV: 'off', GOWORK: 'off',
    GOTOOLCHAIN: 'local', CGO_ENABLED: '0', GOFLAGS: '', GOROOT: '', GOOS: '', GOARCH: '' };
}

function localGo(env) {
  for (const dir of env.PATH.split(path.delimiter).filter(Boolean)) {
    const exe = path.join(dir, 'go' + suffix);
    if (!fs.existsSync(exe)) continue;
    const probe = spawnSync(exe, ['version'], { env, cwd: root, encoding: 'utf8', timeout: 5000 });
    if (probe.status !== 0) continue;
    const version = probe.stdout;
    const match = /^go version go1\.(\d+)\b/.exec(version);
    if (match && Number(match[1]) >= 26) return exe;
  }
}

function digest(file) {
  return createHash('sha256').update(fs.readFileSync(file)).digest('hex');
}

async function fetchGo(name, env) {
  let restore;
  try {
    // npm honors HTTPS_PROXY, but Node fetch does not enable it by default.
    if ((env.https_proxy || env.HTTPS_PROXY) && env.NODE_USE_ENV_PROXY !== '0' &&
        !process.execArgv.includes('--no-use-env-proxy')) {
      restore = http.setGlobalProxyFromEnv?.(env);
    }
    return await fetch('https://dl.google.com/go/' + name, {
      redirect: 'error', signal: AbortSignal.timeout(180000),
    });
  } catch (cause) {
    // Proxy configuration errors may contain credentials. Only print a fixed message.
    throw new Error('Go download failed. Check network and proxy settings or install Go 1.26+ and retry.', { cause });
  } finally {
    restore?.();
  }
}

async function downloadGo(temp, target, env) {
  const name = goVersion + '.' + target + (windows ? '.zip' : '.tar.gz');
  const archive = path.join(temp, name);
  const response = await fetchGo(name, env);
  if (!response.ok) throw new Error('Go download failed: HTTP ' + response.status);
  await pipeline(response.body, fs.createWriteStream(archive, { flags: 'wx', mode: 0o600 }));
  if (digest(archive) !== hashes[target]) throw new Error('Go checksum mismatch');
  const tar = windows ? path.join(process.env.SystemRoot, 'System32', 'tar.exe') : '/usr/bin/tar';
  execFileSync(tar, ['-xf', archive, '-C', temp], { env, cwd: temp });
  return path.join(temp, 'go', 'bin', 'go' + suffix);
}

async function toolchain(temp, env) {
  const go = localGo(env);
  if (go) return go;
  const target = (windows ? 'windows' : process.platform) + '-' +
    (process.arch === 'x64' ? 'amd64' : process.arch);
  if (!hashes[target] || !process.stdin.isTTY) throw new Error('Install Go 1.26+ and retry');
  const prompt = createInterface({ input: process.stdin, output: process.stderr });
  try {
    const reply = await prompt.question('Download temporary ' + goVersion + ' from dl.google.com (~70 MB) and verify SHA-256? [y/N] ');
    if (!/^y(es)?$/i.test(reply.trim())) throw new Error('Download cancelled');
  } finally {
    prompt.close();
  }
  return downloadGo(temp, target, env);
}

function install(staged, dest) {
  const marker = dest + '.sha256';
  const current = fs.lstatSync(dest, { throwIfNoEntry: false });
  const previous = fs.lstatSync(marker, { throwIfNoEntry: false });
  if (previous && !previous.isFile()) throw new Error('Invalid installation record');
  if (current && (!current.isFile() || !previous || digest(dest) !== fs.readFileSync(marker, 'utf8'))) {
    throw new Error('Refusing to replace an unrecognized binary: ' + dest);
  }
  const hash = digest(staged);
  fs.chmodSync(staged, 0o700);
  fs.writeFileSync(staged + '.sha256', hash, { flag: 'wx', mode: 0o600 });
  fs.renameSync(staged, dest);
  fs.renameSync(staged + '.sha256', marker);
}

async function main(args) {
  if (!['codex', 'claude', 'profile'].includes(args[0])) {
    console.error('Usage: lana2a-setup codex|claude|profile [--interface NAME] [--name ALIAS]');
    return args[0] === '--help' ? 0 : 1;
  }
  if (Number(process.versions.node.split('.')[0]) < 22) throw new Error('Node 22+ required');
  const home = os.homedir();
  if (!path.isAbsolute(home)) throw new Error('Home directory must be absolute');
  const bin = privateDir(privateDir(home, '.lana2a'), 'bin');
  const dest = path.join(bin, 'lana2a' + suffix);
  const temp = fs.mkdtempSync(path.join(bin, '.build-'));
  try {
    const env = buildEnv(process.env);
    const go = await toolchain(temp, env);
    const version = fs.readFileSync(path.join(root, 'VERSION'), 'utf8').trim();
    const staged = path.join(temp, path.basename(dest));
    const options = { env, cwd: root, stdio: 'inherit' };
    console.error('Building LANA2A v' + version + ' from source...');
    execFileSync(go, ['mod', 'verify'], options);
    execFileSync(go, ['build', '-mod=readonly', '-trimpath', '-buildvcs=false',
      '-ldflags', '-X main.version=v' + version, '-o', staged, './cmd/lana2a'], options);
    install(staged, dest);
  } finally {
    fs.rmSync(temp, { recursive: true, force: true });
  }
  console.error('Installed ' + dest);
  execFileSync(dest, ['setup', ...args], { stdio: 'inherit', cwd: bin });
  return 0;
}

module.exports = { main, install, privateDir, buildEnv, toolchain, downloadGo };
if (require.main === module) {
  main(process.argv.slice(2)).then(code => { process.exitCode = code; }).catch(err => {
    if (!err.status) console.error(err.message);
    process.exitCode = err.status || 1;
  });
}
