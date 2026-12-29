// Reads zip files, as Xiegu's firmware is offered in. Only what that needs: stored and deflated files, no encryption, no zip64.

const END = 0x06054b50, ENTRY = 0x02014b50, STORED = 0, DEFLATED = 8;

export const isZip = bytes => bytes.length > 22 && bytes[0] === 0x50 && bytes[1] === 0x4b;

/** [{ name, read(): Promise<Uint8Array> }] */
export function filesIn(bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let end = bytes.length - 22;
  while (end >= 0 && view.getUint32(end, true) !== END) end--;
  if (end < 0) throw new Error('This ZIP file is damaged.');
  const files = [];
  let at = view.getUint32(end + 16, true);
  for (let left = view.getUint16(end + 10, true); left > 0; left--) {
    if (at + 46 > bytes.length || view.getUint32(at, true) !== ENTRY) throw new Error('This ZIP file is damaged.');
    const method = view.getUint16(at + 10, true), packed = view.getUint32(at + 20, true), size = view.getUint32(at + 24, true);
    const nameLength = view.getUint16(at + 28, true), more = view.getUint16(at + 30, true) + view.getUint16(at + 32, true), header = view.getUint32(at + 42, true);
    const name = new TextDecoder().decode(bytes.subarray(at + 46, at + 46 + nameLength));
    files.push({
      name,
      async read() {
        const start = header + 30 + view.getUint16(header + 26, true) + view.getUint16(header + 28, true), data = bytes.subarray(start, start + packed);
        if (method === STORED) return data.slice();
        if (method !== DEFLATED) throw new Error(`This page cannot unpack ${name}. Unpack it on your computer and drop the .xgf files here.`);
        const whole = new Uint8Array(await new Response(new Blob([data]).stream().pipeThrough(new DecompressionStream('deflate-raw'))).arrayBuffer());
        if (whole.length !== size) throw new Error('This ZIP file is damaged.');
        return whole;
      },
    });
    at += 46 + nameLength + more;
  }
  return files;
}

/** The firmware files in whatever somebody has chosen: .xgf files, or zip files with some in them, also one in another. */
export async function firmwareIn(name, bytes, depth = 0) {
  if (!isZip(bytes)) return /\.xgf$/i.test(name) ? [{ name: name.split('/').pop(), bytes }] : [];
  if (depth > 2) return [];
  const found = [];
  for (const file of filesIn(bytes))
    if (/\.(xgf|zip)$/i.test(file.name) && !/(^|\/)(__MACOSX\/|\._)/.test(file.name)) found.push(...await firmwareIn(file.name, await file.read(), depth + 1));
  return found;
}
