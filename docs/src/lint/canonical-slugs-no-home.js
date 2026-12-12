import { existsSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { lintCanonicalSlugs } from '../preset/index.js';
import { formatLintFailure, listMdxPages } from '../preset/remark/shared.js';

// This site has no home page: `/` redirects to the Install page (see the
// `redirects` in astro.config.mjs). The vendored preset's `canonicalSlugs`
// lint requires `index.mdx`, and the preset is never edited here, so this
// plugin runs the same lint with `index.mdx` counted as present. Everything
// else the lint checks is unchanged.
const HOME = 'index.mdx';

let cached = null;

export const canonicalSlugsNoHome = function (options = {}) {
  const profile = options.profile ?? 'sdk';
  return (_tree, file) => {
    const docsRoot = join(file.cwd, 'src', 'content', 'docs');
    const key = `${profile}\0${docsRoot}`;
    if (!cached || cached.key !== key) {
      const pages = listMdxPages(docsRoot);
      const repoHasMigrationGuide = existsSync(join(dirname(file.cwd), 'MIGRATION.md'));
      cached = {
        key,
        pages: new Set(pages),
        errs: lintCanonicalSlugs([...pages, HOME], { profile, repoHasMigrationGuide }),
      };
    }
    const here = relative(docsRoot, file.path ?? '');
    // As the preset does: a violation about a page that does not exist (a
    // missing required page) has no page of its own, so every page reports it.
    const mine = cached.errs.filter((e) => e.file === here || !cached.pages.has(e.file));
    for (const e of mine) {
      file.message(`[${e.rule}] ${e.message}`, { line: e.line || 1, column: 1 });
    }
    if (mine.length > 0) {
      file.fail(new Error(formatLintFailure(`canonical-slugs: ${mine.length} violation(s) at ${here}`, mine)));
    }
  };
};
