// Verifies every content page appears in the sidebar, and every sidebar entry
// points at a page that exists.  Run any time:  node scripts/check-sidebar.mjs
//
// Starlight builds a page for every file under src/content/docs whether or not
// the sidebar mentions it, so a new page is reachable by URL and by search but
// invisible in the nav. A dead `slug:` is the opposite failure and does fail
// the build, but it is free to catch here too.
import fs from 'node:fs';
import path from 'node:path';

const CONTENT = 'src/content/docs';
const CONFIG = 'astro.config.mjs';

// The home page is a splash rendered outside the sidebar.
const EXEMPT = new Set(['index']);

const pages = new Set();
(function walk(dir) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(p);
    else if (/\.mdx?$/.test(entry.name)) {
      // A section's index.md is the section's own slug (`apps/index` →
      // `apps`); the top-level index stays `index`, the exempt splash page.
      pages.add(
        path
          .relative(CONTENT, p)
          .replace(/\.mdx?$/, '')
          .replace(/(.)\/index$/, '$1')
      );
    }
  }
})(CONTENT);

// The sidebar is a nested literal in the Astro config; every leaf is a
// `slug: '...'`, so reading them out beats importing and running the config.
const config = fs.readFileSync(CONFIG, 'utf8');
const slugs = new Set(
  [...config.matchAll(/slug: '([^']+)'/g)].map((m) => m[1])
);

const problems = [];
for (const page of [...pages].sort()) {
  if (!slugs.has(page) && !EXEMPT.has(page)) {
    problems.push(`NOT IN SIDEBAR  ${page}`);
  }
}
for (const slug of [...slugs].sort()) {
  if (!pages.has(slug)) problems.push(`NO SUCH PAGE    ${slug}`);
}

for (const p of problems) console.log(p);
console.log(
  `\n${pages.size} pages, ${slugs.size} sidebar entries, ${problems.length} problems`
);
process.exit(problems.length ? 1 : 0);
