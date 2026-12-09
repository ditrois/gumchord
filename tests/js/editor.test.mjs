import test from 'node:test';
import assert from 'node:assert/strict';
import {slugify} from '../../public/assets/editor.mjs';
test('creates safe readable slugs from song and artist titles',()=>{
 assert.equal(slugify('Lagu Baru — Studio Kita!'),'lagu-baru-studio-kita');
 assert.equal(slugify('  Café Senja & Pagi  '),'cafe-senja-pagi');
 assert.equal(slugify('GumChord 2026'),'gumchord-2026');
});
test('does not generate slashes or HTML in slugs',()=>{assert.equal(slugify('../<script>hello</script>'),'script-hello-script');assert.equal(slugify('你好'),'');});
test('bounds slug length and removes trailing separators',()=>{const slug=slugify('A'.repeat(149)+' / rest');assert.equal(slug.length,149);assert.ok(!slug.endsWith('-'));assert.equal(slugify(''),'');});
