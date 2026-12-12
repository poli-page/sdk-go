import { existsSync, readdirSync } from 'node:fs';
import { dirname, join, relative } from 'node:path';
import { lintCanonicalSlugs } from '../preset/index.js';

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
    if (!cached || cached.docsRoot !== docsRoot) {
      const pages = listPages(docsRoot);
      const repoHasMigrationGuide = existsSync(join(dirname(file.cwd), 'MIGRATION.md'));
      cached = {
        docsRoot,
        errs: lintCanonicalSlugs([...pages, HOME], { profile, repoHasMigrationGuide }),
      };
    }
    const here = relative(docsRoot, file.path ?? '');
    const mine = cached.errs.filter((e) => e.file === here);
    for (const e of mine) {
      file.message(`[${e.rule}] ${e.message}`, { line: e.line || 1, column: 1 });
    }
    if (mine.length > 0) {
      const lines = mine.map((e) => `  ${e.file}:${e.line}  [${e.rule}]  ${e.message}`);
      file.fail(new Error([`canonical-slugs: ${mine.length} violation(s) at ${here}`, ...lines].join('\n')));
    }
  };
};

function listPages(root, prefix = '') {
  const out = [];
  for (const entry of readdirSync(root, { withFileTypes: true })) {
    const rel = prefix ? `${prefix}/${entry.name}` : entry.name;
    if (entry.isDirectory()) out.push(...listPages(join(root, entry.name), rel));
    else if (entry.name.endsWith('.mdx')) out.push(rel);
  }
  return out;
}
