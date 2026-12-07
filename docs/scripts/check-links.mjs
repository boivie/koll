// Verifies every internal link and anchor in the built site resolves.
// Run after `npm run build`:  node scripts/check-links.mjs [dist-dir]
//
// Astro does not fail the build on a dead in-content link, and the docs use
// root-absolute hrefs ('/getting-started/concepts/') that a rehype plugin
// rewrites to include the base path, so a renamed page or a heading whose slug
// changed goes unnoticed without this check.
import fs from 'node:fs';
import path from 'node:path';

const ROOT = process.argv[2] ?? 'dist';
const ASSET =
  /\.(png|jpe?g|svg|ico|js|css|json|xml|txt|webmanifest|woff2?|html)$/;

if (!fs.existsSync(ROOT)) {
  console.error(`${ROOT}/ not found — run \`npm run build\` first.`);
  process.exit(2);
}

/** url path -> { file, ids } for every rendered page. */
const pages = new Map();
(function walk(dir) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(p);
    else if (entry.name === 'index.html') {
      const url = '/' + path.relative(ROOT, p).replace(/index\.html$/, '');
      const html = fs.readFileSync(p, 'utf8');
      const ids = new Set(
        [...html.matchAll(/\sid="([^"]+)"/g)].map((m) => m[1])
      );
      pages.set(url, { file: p, ids });
    }
  }
})(ROOT);

let checked = 0;
const broken = [];

for (const [url, { file }] of pages) {
  const html = fs.readFileSync(file, 'utf8');
  for (const m of html.matchAll(/href="(\/[^"#]*)(#[^"]*)?"/g)) {
    const [, target, frag] = m;
    if (ASSET.test(target)) continue;
    checked++;

    // The default build is at the root, so a link is its page's key once
    // normalised to a trailing slash.
    const key = target.endsWith('/') ? target : target + '/';

    if (!pages.has(key)) {
      broken.push(`DEAD PAGE    ${url} -> ${target}`);
      continue;
    }
    if (frag) {
      const id = decodeURIComponent(frag.slice(1));
      if (!pages.get(key).ids.has(id)) {
        broken.push(`DEAD ANCHOR  ${url} -> ${target}${frag}`);
      }
    }
  }
}

for (const b of broken) console.log(b);
console.log(
  `\n${pages.size} pages, ${checked} internal links, ${broken.length} broken`
);
process.exit(broken.length ? 1 : 0);
