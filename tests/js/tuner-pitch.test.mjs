import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {detectPitch,midiFrequency,tuningReading} from '../../public/assets/tuner-pitch.mjs';

const wave=(frequency,sampleRate=48000,{harmonics=[1,.3,.12],amplitude=.22,offset=0,detune=0}={})=>Float32Array.from({length:4096*2**Math.max(0,Math.ceil(Math.log2(sampleRate/48000)))},(_,i)=>offset+amplitude*harmonics.reduce((sum,value,h)=>sum+value*Math.sin(2*Math.PI*frequency*2**(detune/1200)*(h+1)*i/sampleRate),0));

test('shared presets have the correct string numbers, octaves and A4 reference',async()=>{
 const presets=JSON.parse(await readFile(new URL('../../resources/tunings.json',import.meta.url),'utf8'));
 assert.deepEqual(presets.map(p=>p.strings.map(s=>[s.number,s.note,s.midi])),[
  [[6,'E2',40],[5,'A2',45],[4,'D3',50],[3,'G3',55],[2,'B3',59],[1,'E4',64]],
  [[6,'A2',45],[5,'D3',50],[4,'G3',55],[3,'C4',60],[2,'E4',64],[1,'A4',69]],
  [[4,'G4',67],[3,'C4',60],[2,'E4',64],[1,'A4',69]]
 ]);
 assert.equal(midiFrequency(69),440);
 assert.ok(Math.abs(midiFrequency(40)-82.4069)<.001);
});

test('pitch detection covers all instrument strings at 44.1, 48, 96 and 192 kHz',()=>{
 for(const rate of [44100,48000,96000,192000])for(const midi of [40,45,50,55,59,60,64,67,69])for(const detune of [-35,0,28]){
  const expected=midiFrequency(midi)*2**(detune/1200);
  const result=detectPitch(wave(midiFrequency(midi),rate,{detune}),rate);
  assert.ok(result,`${rate} Hz MIDI ${midi} at ${detune} cents`);
  assert.ok(Math.abs(1200*Math.log2(result.frequency/expected))<2,`${result.frequency} instead of ${expected}`);
  assert.ok(result.confidence>.85);
 }
});

test('strong harmonics and a DC offset do not silently select the octave',()=>{
 for(const midi of [40,45,55,64,69]){
  const frequency=midiFrequency(midi);
  const result=detectPitch(wave(frequency,48000,{harmonics:[.3,1,.4],amplitude:.18,offset:.12}),48000);
  assert.ok(result);
  assert.ok(Math.abs(1200*Math.log2(result.frequency/frequency))<3,`${result.frequency} instead of ${frequency}`);
 }
});

test('silence, weak signal, noise, clipping and invalid buffers have no trustworthy reading',()=>{
 let seed=42;
 const noise=Float32Array.from({length:4096},()=>{seed=(Math.imul(seed,1664525)+1013904223)>>>0;return (seed/2**32-.5)*.3;});
 for(const input of [new Float32Array(4096),new Float32Array(4096).fill(.3),wave(110,48000,{amplitude:.001}),noise,new Float32Array(4096).fill(1),new Float32Array(100),new Float32Array(4096).fill(NaN)])assert.equal(detectPitch(input,48000),null);
 assert.equal(detectPitch(wave(110),NaN),null);
});

test('flat, sharp and in-tune are relative to the selected string; wrong octaves are flagged',()=>{
 const f=midiFrequency(40);
 for(const [cents,direction] of [[-20,'flat'],[20,'sharp'],[-4,'in-tune'],[4,'in-tune'],[1200,'far'],[-1200,'far']]){
  const result=tuningReading(f*2**(cents/1200),40);
  assert.ok(Math.abs(result.cents-cents)<.000001);
  assert.equal(result.direction,direction);
 }
 assert.equal(tuningReading(f,40).note,'E2');
 assert.equal(tuningReading(f*4,64).note,'E4');
 for(const invalid of [0,-1,NaN,Infinity])assert.equal(tuningReading(invalid,40),null);
});
