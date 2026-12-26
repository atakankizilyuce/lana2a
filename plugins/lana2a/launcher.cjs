// Regenerate the client manifests with "node plugins/lana2a/launcher.cjs".
// Codex does not expand plugin-root variables in stdio arguments. Embed the
// same self-contained launcher in both manifests so cwd remains the project.
const fs = require('node:fs');
const path = require('node:path');

function launch(client) {
  const fs = require('node:fs');
  const path = require('node:path');
  const { spawn } = require('node:child_process');
  const win = process.platform === 'win32';
  const home = require('node:os').homedir();

  function checked(file, directory) {
    const stat = path.isAbsolute(home) && fs.lstatSync(file, { throwIfNoEntry: false });
    const expectedType = stat && (directory ? stat.isDirectory() : stat.isFile());
    if (!expectedType || (!win && (stat.uid !== process.getuid() || (stat.mode & 0o022)))) {
      console.error('Missing or unsafe LANA2A installation. Run LANA2A setup profile.');
      process.exit(1);
    }
    return file;
  }

  const root = checked(path.join(home, '.lana2a'), true);
  const bin = checked(path.join(root, 'bin'), true);
  const exe = checked(path.join(bin, win ? 'lana2a.exe' : 'lana2a'), false);
  const child = spawn(exe, ['mcp', client], { stdio: 'inherit' });
  child.on('error', err => {
    console.error('Cannot start LANA2A:', err.message);
    process.exitCode = 1;
  });
  child.on('exit', code => { process.exitCode = code ?? 1; });
  for (const signal of ['SIGINT', 'SIGTERM']) {
    process.on(signal, () => child.kill(signal));
  }
}

function manifest(client) {
  const source = launch.toString().replaceAll('\r\n', '\n');
  const server = {
    command: 'node',
    args: ['--input-type=commonjs', '--eval', `(${source})(process.argv[1])`, client],
  };
  if (client === 'codex') {
    server.env_vars = [
      'HOME', 'PATH', 'CODEX_HOME', 'XDG_CONFIG_HOME', 'XDG_RUNTIME_DIR',
      'DBUS_SESSION_BUS_ADDRESS', 'APPDATA', 'USERPROFILE',
    ];
  }
  return { mcpServers: { lana2a: server } };
}

module.exports = { manifest, launch };
if (require.main === module) {
  for (const client of ['codex', 'claude']) {
    const file = path.join(__dirname, client + '.json');
    fs.writeFileSync(file, JSON.stringify(manifest(client), null, 2) + '\n');
  }
}
