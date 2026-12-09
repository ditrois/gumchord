import test from 'node:test';
import assert from 'node:assert/strict';
import {transposeChord,transposeText} from '../../public/assets/chords.mjs';
test('transposes roots, qualities, accidentals and slash bass',()=>{
 for(const [input,steps,expected] of [['C',2,'D'],['Am',-2,'Gm'],['F#m7',1,'Gm7'],['Bbmaj7',2,'Cmaj7'],['C/G',2,'D/A'],['Db/Ab',-1,'C/G'],['Gsus4',1,'G#sus4'],['Bdim',1,'Cdim']])assert.equal(transposeChord(input,steps),expected);
});
test('wraps octaves and reset preserves original spelling',()=>{
 assert.equal(transposeChord('Cb',0),'Cb');assert.equal(transposeChord('Bb7',12),'Bb7');assert.equal(transposeChord('C',-25),'B');assert.equal(transposeChord('B',25),'C');
});
test('supports all chromatic positions',()=>{
 const names=['C','C#','D','D#','E','F','F#','G','G#','A','A#','B'];for(let i=0;i<12;i++)for(let j=-12;j<=12;j++)assert.equal(transposeChord(names[i],j),names[(i+j+24)%12]);
});
test('unknown tokens and invalid offsets are preserved',()=>{for(const text of ['hello','[C]','C/<script>','H','<img>'])assert.equal(transposeChord(text,2),text);assert.equal(transposeChord('C',NaN),'C');});
test('ChordPro preserves lyrics, annotations and unrecognized tokens',()=>{assert.equal(transposeText('[C]Cinta [G/B]kita [intro]\nCerita C bukan chord',2),'[D]Cinta [A/C#]kita [intro]\nCerita C bukan chord');});
test('chord-only rows preserve spacing and bar lines',()=>{assert.equal(transposeText('C   G/B | Am7 F\nBersama pulang',2),'D   A/C# | Bm7 G\nBersama pulang');});
test('multiline input and negative offsets work',()=>{assert.equal(transposeText('[D]Pagi\n[Em]Hari',-2),'[C]Pagi\n[Dm]Hari');});
