import { defineConfig } from 'astro/config';
import { fileURLToPath } from 'node:url';
import mdx from '@astrojs/mdx';
import starlight from '@astrojs/starlight';
import { unified } from '@astrojs/markdown-remark';

import {
  polipagePreset,
  enforcePageShape,
} from './src/preset/index.js';
import { canonicalSlugsNoHome } from './src/lint/canonical-slugs-no-home.js';
import { withTheme } from './src/preset/theme/with-theme.js';
import { rehypeInlineCodeBreaks } from './src/preset/theme/inline-code-breaks.js';

// The preset lives at docs/src/preset/. It's vendored from the
// sdk-docs-preset reference repo; see docs/src/preset/README.md.
// The `@preset` alias is what every MDX file uses to import shared
// components (e.g. `@preset/components/ApiKeyCallout.astro`) and the
// shared CSS path (`@preset/styles/poli-page.css`).
const presetRoot = fileURLToPath(new URL('./src/preset', import.meta.url));
// The pages embed the compiled snippet files of the repo's examples/.
const examplesRoot = fileURLToPath(new URL('../examples', import.meta.url));

// The page-set lint, with the SDK profile (the default). It goes in both places:
// `markdown.processor` lints `.md` pages, `mdx()` lints `.mdx` pages.
// `canonicalSlugsNoHome` is the preset's `canonicalSlugs` for a site with no home page.
const lint = [enforcePageShape, canonicalSlugsNoHome];

// Run `astro build` from this folder (`npm run build` in docs/): the preset
// and the lint read the pages from the working directory.
export default defineConfig({
  site: 'https://poli-page.github.io',
  base: '/sdk-go',
  // The site has no home page: `/` opens on Install.
  redirects: { '/': '/sdk-go/getting-started/install/' },
  vite: {
    resolve: {
      alias: { '@preset': presetRoot, '@examples': examplesRoot },
    },
  },
  markdown: {
    // `rehypeInlineCodeBreaks` keeps inline code chips whole and lets a wide table
    // scroll. It goes here only: `.mdx` pages inherit this list, along with what
    // Starlight and Expressive Code add to it. A `rehypePlugins` on `mdx()` would
    // replace that list, and code blocks and heading anchors would be lost.
    processor: unified({ remarkPlugins: lint, rehypePlugins: [rehypeInlineCodeBreaks] }),
  },
  integrations: [
    starlight(
      withTheme(
        polipagePreset({
          language: 'go',
          repo: 'poli-page/sdk-go',
          package: { kind: 'go-module', path: 'github.com/poli-page/sdk-go' },
          minRuntime: '1.25',
        }),
      ),
    ),
    // After starlight(), so Starlight uses this mdx() instead of its own.
    mdx({ optimize: true, gfm: true, remarkPlugins: lint }),
  ],
});
