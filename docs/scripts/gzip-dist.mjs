// Pre-compresses the built docs site for embedding into the koll binary.
// Every file in dist/ is replaced by a gzipped `<name>.gz`; the Go handler
// serves those bytes verbatim with `Content-Encoding: gzip`.
//
// Compressing at build time keeps the binary small, and no request ever
// decompresses anything: the stored bytes are the response body.
import { readdir, readFile, writeFile, unlink } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync, constants } from 'node:zlib';

const dist = join(dirname(fileURLToPath(import.meta.url)), '..', 'dist');

let files = 0;
let raw = 0;
let packed = 0;

async function walk(dir) {
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      await walk(path);
      continue;
    }
    if (!entry.isFile() || path.endsWith('.gz')) continue;
    const body = await readFile(path);
    const gz = gzipSync(body, { level: constants.Z_BEST_COMPRESSION });
    await writeFile(path + '.gz', gz);
    await unlink(path);
    files++;
    raw += body.length;
    packed += gz.length;
  }
}

await walk(dist);

const mb = (n) => (n / 1048576).toFixed(1) + ' MB';
console.log(`gzip-dist: ${files} files, ${mb(raw)} -> ${mb(packed)}`);
