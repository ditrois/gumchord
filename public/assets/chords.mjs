const sharpNames = ['C','C#','D','D#','E','F','F#','G','G#','A','A#','B'];
const flatNames = ['C','Db','D','Eb','E','F','Gb','G','Ab','A','Bb','B'];
const naturals = {C:0,D:2,E:4,F:5,G:7,A:9,B:11};
const pattern = /^([A-G])([#b]?)(m|maj|min|dim|aug|sus|add|M|Δ|ø|°|\+|[0-9]|\(|\)|#|b)*(?:\/([A-G])([#b]?))?$/;
export function transposeChord(chord, steps) {
 if (!Number.isInteger(steps) || !pattern.test(chord)) return chord;
 if (steps % 12 === 0) return chord;
 const match = chord.match(/^([A-G])([#b]?)(.*)$/);
 const pitch = (note, accidental) => (naturals[note] + (accidental === '#' ? 1 : accidental === 'b' ? -1 : 0) + steps % 12 + 24) % 12;
 const names = match[2] === 'b' || /\/[A-G]b$/.test(chord) ? flatNames : sharpNames;
 const suffix = match[3].replace(/\/([A-G])([#b]?)$/, (_, note, accidental) => '/' + names[pitch(note, accidental)]);
 return names[pitch(match[1], match[2])] + suffix;
}
export function transposeText(text, steps) {
 return text.split('\n').map(line => {
  if (line.includes('[')) return line.replace(/\[([^\]\n]+)\]/g, (_, chord) => '[' + transposeChord(chord, steps) + ']');
  const tokens = line.trim().split(/\s+/);
  if (tokens.length && tokens.every(token => pattern.test(token) || /^[|:—-]+$/.test(token))) {
   return line.replace(/\S+/g, token => transposeChord(token, steps));
  }
  return line;
 }).join('\n');
}
