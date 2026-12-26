// Run with node --test tests/site/pages.test.cjs from the repository root.
const assert = require('node:assert/strict');
const { test } = require('node:test');
const fs = require('node:fs');
const path = require('node:path');

const base = 'https://atakankizilyuce.github.io/lana2a/';
const paths = { en: '', tr: 'tr/' };
const pairs = ['codex-codex', 'codex-claude', 'claude-claude'];
const root = path.resolve('site');

for (const [lang, prefix] of Object.entries(paths)) {
  test('README website badge links to the ' + lang + ' demo', () => {
    const file = lang === 'en' ? 'README.md' : 'README.tr.md';
    const readme = fs.readFileSync(file, 'utf8');
    const badge = readme.split('\n').find(line => line.endsWith('](' + base + prefix + ')'));
    assert.ok(badge, 'Missing localized website link in ' + file);
    assert.match(badge, /^\[!\[[^\]]+\]\([^)]+\)\]/);
  });

  test('Local assets, language links and search metadata for ' + lang, () => {
    const html = fs.readFileSync(path.join(root, prefix, 'index.html'), 'utf8');
    const url = base + prefix;
    assert.ok(html.includes('<html lang="' + lang + '">'));
    assert.ok(html.includes('rel="canonical" href="' + url + '"'));
    assert.ok(html.includes('property="og:image" content="' + url + 'preview.png"'));
    assert.ok(fs.statSync(path.join(root, prefix, 'preview.png')).size > 0);
    const metadata = JSON.parse(html.match(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/)[1]);
    assert.equal(metadata.inLanguage, lang);
    assert.equal(metadata.url, url);
    for (const [other, folder] of Object.entries(paths)) {
      assert.ok(html.includes('rel="alternate" hreflang="' + other + '" href="' + base + folder + '"'));
      const link = html.match(new RegExp('<a lang="' + other + '" [^>]*href="([^"]+)"[^>]*>'));
      assert.equal(new URL(link[1], url).href, base + folder);
      assert.equal(link[0].includes('aria-current="page"'), other === lang);
    }
    for (const [, target] of html.matchAll(/(?:href|src)="([^"]+)"/g)) {
      if (target.startsWith('https://')) continue;
      if (target.startsWith('#')) {
        assert.ok(html.includes('id="' + target.slice(1) + '"'), target);
      } else {
        const resolved = new URL(target, url).href;
        assert.ok(resolved.startsWith(base), target);
        assert.ok(fs.existsSync(path.join(root, resolved.slice(base.length))), target);
      }
    }
  });

  test('Control icons use scalable symbols for ' + lang, () => {
    const html = fs.readFileSync(path.join(root, prefix, 'index.html'), 'utf8');
    const icons = [...html.matchAll(/<svg\b[^>]*>\s*<use href="#([^"]+)"/g)].map(match => match[1]);
    for (const name of ['download', 'terminal', 'asterisk', 'exchange']) {
      assert.ok(icons.includes(name), 'Missing control icon ' + name);
    }
    for (const name of new Set(icons)) {
      assert.ok(html.includes('<symbol id="' + name + '" viewBox="0 0 24 24"'), name);
    }
    assert.doesNotMatch(html, /<svg(?![^>]*viewBox)[^>]*>\s*<path\b/);
  });

  test('Demo and installer controls for ' + lang, () => {
    const html = fs.readFileSync(path.join(root, prefix, 'index.html'), 'utf8');
    const buttons = [...html.matchAll(/<button [^>]*value="([^"]+)"/g)].map(match => match[1]);
    assert.deepEqual(buttons, [...pairs, 'codex', 'claude']);
    const labels = JSON.parse(html.match(/<script id="demo-text" type="application\/json">([\s\S]*?)<\/script>/)[1]);
    assert.deepEqual(labels.steps.map(step => step.length), [4, 4, 4, 4, 2]);
    assert.ok(labels.steps[0][1].includes('{sender}'));
    assert.ok(labels.steps[1][0].includes('{receiver}'));
    assert.ok(labels.steps[2][1].includes('{receiver}'));
    assert.ok(labels.steps[3][1].includes('{sender}'));
    const command = html.match(/<code>(.*?)<\/code>/)[1].replaceAll(/<[^>]+>/g, '');
    assert.equal(command, 'npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main codex');
  });
}
