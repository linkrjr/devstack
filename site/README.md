# Documentation site

The site at https://linkrjr.github.io/devstack/ is an Astro Starlight site. Its docs pages are generated from the repository's `README.md`. The landing page is hand-written.

Use Bun for everything here. Do not use npm, yarn or pnpm.

## Commands

Run these from `site/`.

| Command | What it does |
|---|---|
| `bun install` | Installs dependencies from `bun.lock`. |
| `bun run dev` | Generates the pages, then starts `astro dev`. Generation runs once, so restart it after you edit the README. |
| `bun run build` | Generates the pages, runs `astro build` into `dist/`, then checks every internal link and anchor in `dist/`. |
| `bun run generate` | Only generates the pages into `src/content/docs/`. |
| `bun run preview` | Serves `dist/` from the last `bun run build`. |
| `bun test` | Runs the generator, link, landing page and hero tests, including a check of the real README and of the hero image file. |

## How the pages are made

`scripts/generate.ts` reads `../README.md` and writes one page per `##` section into `src/content/docs/`. The steps are in `scripts/readme.ts`:

- The text before the first `##` becomes the `Overview` page.
- Each other `##` section becomes a page, in README order. The sidebar follows that order.
- `Testing` is not published. The sidebar has a "Contributing" link to its section on GitHub.
- A page's URL comes from its heading text, using GitHub's slug rules with dots turned into spaces. For example, `## Project config: \`devstack.yaml\`` becomes `/devstack/project-config-devstack-yaml/`.
- `overview`, `index` and `404` are reserved. A heading that would produce one of them fails the build.
- Each page gets its title, an "Edit page" link to `README.md` on GitHub, and its sidebar order.

The generated pages are git-ignored. Do not edit them, because the next build overwrites them. The generator removes only the pages it wrote earlier, which it recognises by a marker line.

Hand-written files in `src/content/docs/` are `index.mdx` (the landing page) and `404.mdx`. `index.mdx` lists the services by hand. `scripts/landing.test.ts` fails if a service in the README Services table is missing from it.

## Landing page hero image

The landing page hero has a background image. Its files:

| File | What it is |
|---|---|
| `src/assets/hero/hero-background.svg` | The image source, written by hand as SVG. |
| `src/assets/hero/prompt.md` | The exact prompt the SVG was made from, and the generator (Claude, as SVG). |
| `src/assets/hero/hero-background.webp` | The image the page uses. |
| `src/styles/hero.css` | The background and the theme overlay. Loaded through `customCss` in `astro.config.ts`. |

The CSS paints the image on a pseudo-element of the hero, and only when the element has `data-has-hero` (the landing page). Docs pages and the sections below the hero have no background image. The image is decorative and is not announced to screen readers.

The build and the Pages workflow do not regenerate the image and make no call to any AI service. Nothing needs a secret.

To change the image, edit the SVG and the prompt together, then re-render the WebP:

1. Render `hero-background.svg` at 2400x1200 with headless Chrome to a PNG.
2. Encode the PNG to `hero-background.webp` with `cwebp`.

There is no script for these steps. `scripts/hero-image.test.ts` fails if the WebP is over 300 KB, is narrower than 1920 px, or is not WebP. It also fails if the prompt does not name devstack and the services the image stands for, or if the SVG contains text, fonts or embedded images.

The overlay sits between the image and the text. Its colours are the `--hero-overlay` variables in `hero.css`: one for dark mode and one for light mode, selected by Starlight's `data-theme`. `scripts/hero-style.test.ts` fails if the hero title, tagline or button text falls below WCAG AA contrast over the overlay, so run `bun test` after changing either the overlay or the text colours.

## Link rules

Links in the README are rewritten for the site:

| README link | Site link |
|---|---|
| `#anchor` to a heading on the same page | `#anchor` on that page |
| `#anchor` to a heading in another section | `/devstack/<page>/#anchor` |
| `#anchor` to a page's own `##` heading | `/devstack/<page>/` |
| `#anchor` to a heading in `Testing` | `README.md` on GitHub, at that anchor |
| `README.md#anchor` or `./README.md#anchor` | Same as `#anchor` |
| A path to a file in the repository | `https://github.com/linkrjr/devstack/blob/main/<path>` |
| A path to a directory in the repository | `https://github.com/linkrjr/devstack/tree/main/<path>` |
| Any URL with a scheme, or starting with `//` | Unchanged |

Anchors are matched the way GitHub numbers them. A duplicated heading `foo` is `foo` and `foo-1` on GitHub, and the site numbers duplicates within each page.

A link to a missing anchor or a missing file fails `bun run generate` and `bun run build`. The error gives the README line, the link and the section it is in. In GitHub Actions, each error is also reported as an annotation.

## Base path and URLs

The site is served at `https://linkrjr.github.io/devstack/`. `astro.config.ts` sets `site` to `https://linkrjr.github.io` and `base` to `/devstack/`. The `BASE` constant in `scripts/readme.ts` must match it.

Write internal links in hand-written pages with the base included, for example `/devstack/install/`. `scripts/check-dist.ts` fails the build on a root-relative link outside the base path, on a missing page, and on a missing heading id.

The GitHub links are built from `REPO_URL`, `README_URL` and `EDIT_URL` in `scripts/readme.ts`. The header GitHub link uses `REPO_URL` in `astro.config.ts`, and the "Edit page" and "Contributing" links use the other two.

## Deployment

`.github/workflows/pages.yml` builds the site on every pull request, including the link check. Nothing is published from a pull request. A push to `main` that changes `README.md`, `site/` or the workflow builds the site and publishes `site/dist`. A manual run publishes it too.

## Analytics

Every page loads the GoatCounter script (`https://devstack.goatcounter.com`) as the last element before `</body>`. `src/components/PageFrame.astro` adds it by overriding Starlight's `PageFrame` component, registered under `components` in `astro.config.ts`.
