import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

// TinyMCE 7 is GPL-2.0-or-later. The notices shipped with the image must be the ones of the version in use (LST-104).
const read = (rel) => readFileSync(new URL(rel, import.meta.url), 'utf8');
const pkg = JSON.parse(read('../node_modules/tinymce/package.json'));
const dir = '../public/static/tinymce/licenses/';

test('the license notices are those of the installed tinymce', () => {
  assert.equal(read(dir + 'tinymce-license.md'), read('../node_modules/tinymce/license.md'));
  assert.equal(read(dir + 'tinymce-notices.txt'), read('../node_modules/tinymce/notices.txt'));
});

test('the README names the installed version and the GPL text is the full license', () => {
  assert.match(read(dir + 'README.md'), new RegExp('TinyMCE ' + pkg.version.replace(/\./g, '\\.') + ' '));
  assert.equal(pkg.license, 'GPL-2.0-or-later');
  assert.match(read(dir + 'GPL-2.0.txt'), /GNU GENERAL PUBLIC LICENSE\s+Version 2, June 1991/);
});

test('the editor runs under the GPL license key', () => {
  assert.match(read('../src/components/RichtextEditor.vue'), /license_key: 'gpl'/);
});
