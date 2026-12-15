const rotations = [
  [7, 12, 17, 22],
  [5, 9, 14, 20],
  [4, 11, 16, 23],
  [6, 10, 15, 21],
];
const constants = Array.from({ length: 64 }, (_, index) =>
  Math.floor(Math.abs(Math.sin(index + 1)) * 2 ** 32),
);

// The upload API expects an MD5 checksum for each chunk.
export function md5(buffer) {
  const input = new Uint8Array(buffer);
  const padded = new Uint8Array(Math.ceil((input.length + 9) / 64) * 64);
  padded.set(input);
  padded[input.length] = 0x80;

  const words = new DataView(padded.buffer);
  const bitLength = input.length * 8;
  words.setUint32(padded.length - 8, bitLength, true);
  words.setUint32(padded.length - 4, Math.floor(bitLength / 2 ** 32), true);

  const state = new Uint32Array([0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476]);
  for (let offset = 0; offset < padded.length; offset += 64) {
    let [a, b, c, d] = state;
    for (let step = 0; step < 64; step++) {
      const round = step >> 4;
      let mix;
      let word;
      switch (round) {
        case 0:
          mix = (b & c) | (~b & d);
          word = step;
          break;
        case 1:
          mix = (d & b) | (~d & c);
          word = (5 * step + 1) % 16;
          break;
        case 2:
          mix = b ^ c ^ d;
          word = (3 * step + 5) % 16;
          break;
        default:
          mix = c ^ (b | ~d);
          word = (7 * step) % 16;
      }
      const sum = a + mix + constants[step] + words.getUint32(offset + word * 4, true);
      const shift = rotations[round][step % 4];
      const next = (b + ((sum << shift) | (sum >>> (32 - shift)))) | 0;
      a = d;
      d = c;
      c = b;
      b = next;
    }
    state[0] += a;
    state[1] += b;
    state[2] += c;
    state[3] += d;
  }

  const result = new Uint8Array(16);
  const output = new DataView(result.buffer);
  state.forEach((word, index) => output.setUint32(index * 4, word, true));
  return Array.from(result, (byte) => byte.toString(16).padStart(2, "0")).join("");
}
