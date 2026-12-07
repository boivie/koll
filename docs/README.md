# Koll documentation

The user documentation, built with [Starlight](https://starlight.astro.build/)
(Astro). The same pages are published to GitHub Pages and embedded in the
`koll` binary, which serves them at `/docs`.

```bash
cd docs
npm install
npm run dev      # http://localhost:4321/
```

- `npm run build`: the site in `dist/`, at the root.
- `npm run build:embed`: the copy the binary embeds, based at `/docs` with
  every file gzipped. `go build` needs this one (`scripts/ci.sh embed` runs
  it).
- `node scripts/check-sidebar.mjs`: every page is in the sidebar, and every
  sidebar entry is a page.
- `node scripts/check-links.mjs` (after `npm run build`): every internal link
  and anchor resolves.

Three reference pages are generated, from the agent guide and the command
tree, so they say what `koll --help` says: `reference/cli.md`,
`reference/errors.md` and `reference/plan-document.md`, with the plan
document's schema in `public/plan.schema.json`. Change their text in
`internal/guide/topics`, the commands' help (`internal/cli`) or the
renderer (`cmd/koll/reference_test.go`), then regenerate them from the
repository's root with `go test ./cmd/koll -update`; the test fails while
they are out of date. `reference/api.md` is written by hand.

Add a page as a Markdown file under `src/content/docs/` and list it in the
`sidebar` in `astro.config.mjs`. Link between pages with root paths
(`/getting-started/concepts/`); the build adds the base.

Write for the reader: lead with what they want to do, say each thing once and
link to it elsewhere, use tables for anything parallel, and give examples that
work when pasted. The agent guide (`internal/guide/topics`, `koll --help`) is
the full reference for agents; these pages are for the people who run Koll
and work beside its agents.
