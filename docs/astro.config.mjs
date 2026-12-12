// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

// One source, three builds, told apart by two variables:
//
// - `npm run dev` and `npm run build`: at the root, with no canonical origin.
//   The link check runs on this build.
// - GitHub Pages (.github/workflows/docs.yml): the project site,
//   DOCS_SITE=https://boivie.github.io and DOCS_BASE=/koll.
// - `npm run build:embed`, the copy the koll binary serves at /docs:
//   DOCS_BASE=/docs and an empty DOCS_SITE, since a self-hosted server has no
//   canonical public origin to advertise.
const SITE = process.env.DOCS_SITE ?? '';
const BASE = process.env.DOCS_BASE ?? '/';

// The base with exactly one trailing slash ('/docs/' for the embed).
const BASE_SLASH = BASE.endsWith('/') ? BASE : BASE + '/';

/**
 * Astro puts `base` in front of the URLs it generates (assets, the sidebar,
 * the home link) but not in front of root-relative links written in Markdown.
 * This rehype plugin rewrites an in-content `href="/foo"` to
 * `href="<base>/foo"`, so pages link naturally (`/getting-started/concepts/`)
 * and resolve under any base.
 */
function rehypeBaseLinks() {
  return (tree) => {
    const visit = (node) => {
      if (
        node.type === 'element' &&
        node.tagName === 'a' &&
        typeof node.properties?.href === 'string'
      ) {
        const href = node.properties.href;
        if (
          href.startsWith('/') &&
          !href.startsWith('//') &&
          !href.startsWith(BASE_SLASH)
        ) {
          node.properties.href = BASE_SLASH + href.slice(1);
        }
      }
      if (Array.isArray(node.children)) node.children.forEach(visit);
    };
    visit(tree);
  };
}

export default defineConfig({
  site: SITE || undefined,
  base: BASE,
  markdown: {
    rehypePlugins: BASE_SLASH === '/' ? [] : [rehypeBaseLinks],
  },
  integrations: [
    starlight({
      title: 'Koll',
      // The web app's icon (web/public/koll.svg), copied.
      favicon: '/koll.svg',
      description:
        'A self-hosted task tracker for humans and AI agents working together.',
      social: [
        {
          icon: 'github',
          label: 'GitHub',
          href: 'https://github.com/boivie/koll',
        },
      ],
      editLink: {
        baseUrl: 'https://github.com/boivie/koll/edit/main/docs/',
      },
      // Every page under src/content/docs is listed here;
      // scripts/check-sidebar.mjs fails when one is missing.
      sidebar: [
        {
          label: 'Getting Started',
          items: [
            { label: 'Introduction', slug: 'getting-started/introduction' },
            { label: 'Quick Start', slug: 'getting-started/quick-start' },
            { label: 'Core Concepts', slug: 'getting-started/concepts' },
          ],
        },
        {
          label: 'Concepts',
          items: [
            { label: 'Tasks and the Brief', slug: 'concepts/tasks' },
            { label: 'Plans and Steps', slug: 'concepts/plans-and-steps' },
            { label: 'Waiting: Wait Steps, Timers and Asks', slug: 'concepts/waiting' },
            { label: 'Whose Turn It Is', slug: 'concepts/whose-turn' },
            { label: 'Attention', slug: 'concepts/attention' },
            { label: 'Comments and Steering', slug: 'concepts/comments' },
            { label: 'The Case File', slug: 'concepts/case-file' },
            { label: 'History and Guardrails', slug: 'concepts/history' },
            { label: 'Versions and Conflicts', slug: 'concepts/versions' },
            { label: 'References and Slugs', slug: 'concepts/references' },
            { label: 'Times and Time Zones', slug: 'concepts/times' },
          ],
        },
        {
          label: 'Using the Web App',
          items: [
            { label: 'The Views', slug: 'web-app/views' },
            { label: 'Working on Tasks', slug: 'web-app/tasks' },
            { label: 'Your Settings', slug: 'web-app/settings' },
          ],
        },
        {
          label: 'Working with Agents',
          items: [
            { label: 'Connecting an Agent', slug: 'agents/connecting' },
            { label: 'Roles and Use Cases', slug: 'agents/roles' },
            { label: 'Waking Agents', slug: 'agents/waking' },
            { label: 'Writing a Watcher', slug: 'agents/watchers' },
            { label: 'Running Several Sessions', slug: 'agents/sessions' },
            { label: 'What Your Harness Must Do', slug: 'agents/harness' },
          ],
        },
        {
          label: 'Integrations',
          items: [
            { label: 'Webhooks', slug: 'integrations/webhooks' },
            { label: 'Push Notifications (ntfy)', slug: 'integrations/push-notifications' },
          ],
        },
        {
          label: 'Operations',
          items: [
            { label: 'Deployment', slug: 'operations/deployment' },
            { label: 'Members and Access', slug: 'operations/access' },
            { label: 'Backup and Restore', slug: 'operations/backup-restore' },
            { label: 'Upgrading', slug: 'operations/upgrading' },
            { label: 'Monitoring', slug: 'operations/monitoring' },
            { label: 'Security Model', slug: 'operations/security' },
          ],
        },
        {
          label: 'Reference',
          items: [
            { label: 'CLI Commands', slug: 'reference/cli' },
            { label: 'Errors and Exit Codes', slug: 'reference/errors' },
            { label: 'Plan Document', slug: 'reference/plan-document' },
            { label: 'HTTP API', slug: 'reference/api' },
          ],
        },
      ],
    }),
  ],
});
