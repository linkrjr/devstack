# devstack documentation site on GitHub Pages

Type: FEATURE
Tech stack: Astro Starlight built with Bun, deployed by GitHub Actions to GitHub Pages; existing Go 1.26 CLI (go test) unchanged in behaviour

## Problem
devstack's only documentation is a 600-line README on GitHub. It is hard to navigate and search, and the CLI can only be installed from a clone. A public docs site at linkrjr.github.io/devstack, generated from the README so it never drifts, makes devstack easy to find, read and install.

## User stories
- As a developer evaluating devstack, I can open linkrjr.github.io/devstack and see what it does and how to install it on one screen, so that I can decide quickly whether to try it.
- As a devstack user, I can browse and search the docs by topic, so that I find a service's settings without scrolling the whole README.
- As a devstack user, I can install devstack with one `go install ...@latest` command, so that I don't need to clone the repo.
- As the maintainer, I edit only the README and the site updates itself after merge, so that the docs have one source of truth.

## Acceptance criteria
- AC1: After a push to `main`, a GitHub Actions run builds the site and publishes it to `https://linkrjr.github.io/devstack/`.
- AC2: The deploy workflow can also be started manually and publishes the same way.
- AC3: On a pull request, the site is built (including the link check) and the run fails if the build fails. Nothing is published from a pull request.
- AC4: The home page shows:
  - a one-line description of devstack
  - the `go install github.com/linkrjr/devstack/cmd/devstack@latest` command
  - a short usage example
  - the list of catalog services
  - a "Read the docs" link
- AC5: Every `##` README section except `Testing` is its own docs page, titled by the section heading, with all content rendered (subsections, tables, code blocks).
- AC6: The sidebar lists the pages in README order.
- AC7: The README intro paragraph appears on the site, and no README content outside `Testing` is missing.
- AC8: `Testing` is not on the site. A "Contributing" link goes to the README's Testing section on GitHub.
- AC9: A README link to a heading anchor opens the page that holds that heading, scrolled to it, whether it is on the same page or another one.
- AC10: A README link to a repository file opens that file on GitHub in `linkrjr/devstack` on `main`.
- AC11: Any README link to a missing anchor or file fails the build, and the error names the link.
- AC12: Changing the README and merging to `main` updates the published site with no edit to any site file.
- AC13: Built-in search finds pages by their content (for example, "replica" finds Read replicas).
- AC14: The site has:
  - a light/dark toggle
  - a GitHub link in the header to `https://github.com/linkrjr/devstack`
  - an "Edit page" link on docs pages that opens the README for editing on GitHub
- AC15: The Go module path is `github.com/linkrjr/devstack` and every import uses it. `go build ./...`, `go vet ./...` (with and without `integration`) and `go test ./...` pass.
- AC16: README Install shows `go install github.com/linkrjr/devstack/cmd/devstack@latest` first and keeps `go install ./cmd/devstack` for checkouts.
- AC17: The existing CI workflow still runs and checks the same things.
- AC18: The `skills/devstack` reference to the README still resolves.
- AC19: The README has a short maintainer note on how to preview the site locally with Bun, and says that the site is built from the README.

## Detailed behaviour
**Home page:** a hand-written landing page:
- hero with the name and the one-line pitch
- copyable install command
- a short `devstack up` / `devstack status` example
- the service list, grouped as in the README
- a "Read the docs" button

Requirements are linked, not copied.

**Docs pages:** generated at build time from the README, one per `##` section, in README order, without `Testing`. URLs come from the headings (for example `/devstack/project-config-devstack-yaml/`). `###` and deeper headings form the on-page table of contents. Code blocks keep their syntax highlighting.

**Links:**
- In-README anchors are rewritten to `<page>#<anchor>`.
- Repository file links become `https://github.com/linkrjr/devstack/blob/main/<path>`.
- External links are left unchanged.
- An unresolvable link stops the build. The error names the link and its README section.

**Deployment:** one workflow does both jobs:
- On pull requests it only builds.
- On push to `main` and on a manual run it builds and deploys.

Deploys don't overlap, and a newer run replaces a queued older one. A failed build leaves the published site as it was.

**States:**
- The site is static, so there are no loading states.
- An unknown URL shows the Starlight 404 page with a link home.
- A search with no results shows Starlight's "no results" message.

**Manual prerequisites:** the maintainer renames `linkrjr/infrastructure` to `linkrjr/devstack` and sets the Pages source to "GitHub Actions". Both are listed in the PR description and are not automated.

## Access and permissions
The site is public and read-only. Only pushes to `main` and manual runs by people with write access publish it. The deploy job has only the permissions Pages needs, and the PR path cannot publish.

## Business rules
- The README is the only source of docs content, and no copy of its text is checked into the site.
- Pages are split on `##` only, and `Testing` is the only section left out.
- The base path is `/devstack/`, and every internal link and asset works under it.
- Repository file links always point at `main`.
- Bun is the only JS package manager and runner.

## Scope
- In scope:
  - the Starlight site and landing page
  - the README-to-pages build step, with link rewriting and checking
  - the Pages workflow
  - the Go module rename and import updates
  - the README Install update and maintainer note
- Out of scope:
  - a custom domain
  - PR previews
  - versioned docs
  - analytics
  - branding
  - automating the repo rename or Pages settings
  - CLI behaviour changes
  - rewriting README content
- Must stay unchanged:
  - CLI behaviour and output
  - README sections and wording, apart from the Install addition and the maintainer note
  - the `skills/devstack` and `skills/devstack-init` skills
  - the existing CI checks
