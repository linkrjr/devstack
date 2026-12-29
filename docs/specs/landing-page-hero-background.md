# Landing page AI hero background

Type: FEATURE
Tech stack: Astro Starlight built with Bun (bun test), deployed by GitHub Actions to GitHub Pages; image authored once by Claude as SVG from a written prompt and rendered to WebP locally

## Problem
The devstack landing page hero is plain text on the default theme background, so it gives no visual sense of what devstack does. An AI-generated background showing local servers, containers and cloud services makes the page recognisable at a glance and signals the range of services devstack runs.

## User stories
- As a developer visiting the landing page, I see a hero image that evokes local servers, containers, databases and cloud services, so that I grasp what devstack is about before reading.
- As a visitor using light or dark mode, I can read the hero title, tagline and buttons comfortably over the image.
- As the maintainer, I can see the exact prompt that produced the image, so that I can regenerate a similar image later.

## Acceptance criteria
- AC1: The landing page hero (title, tagline, "Read the docs" and "View on GitHub" buttons) shows the AI-generated image as its background.
- AC2: The image was authored by Claude as SVG from a prompt that names devstack, local servers, cloud, Docker containers, n8n, Redis and Postgres, plus other devstack services (at least: MySQL, MongoDB, Kafka, RabbitMQ, Vault, Keycloak, Grafana, Ollama, LiteLLM, Activepieces).
- AC3: The exact prompt, the generator used (Claude, SVG) and the SVG source are committed in the repo next to the image.
- AC4: The image contains no readable text, letters or logos.
- AC5: The image is in an abstract isometric tech style (server racks, containers, cloud shapes, glowing data lines) in deep blues and purples.
- AC6: The image file is WebP, at most 300 KB, and at least 1920 px wide. A `bun test` test fails if any of these is not true.
- AC7: Hero title, tagline and button text meet WCAG AA contrast (4.5:1 for body text, 3:1 for large text) over the image in light mode and in dark mode.
- AC8: Switching the light/dark toggle changes the overlay over the image to match the theme, with no page reload.
- AC9: The image covers the full hero area without stretching or distortion at 375 px, 768 px, 1280 px and 1920 px viewport widths.
- AC10: The Install, See it run and Services sections, and every docs page, look the same as before (no background image).
- AC11: Screen readers do not announce the image (it is decorative).
- AC12: If the image fails to load, the hero shows the normal theme background and its text stays readable.
- AC13: The site build and the Pages workflow make no call to any AI service and need no new secret.
- AC14: `bun test` and `bun run build` (including the link check) pass, and the Pages workflow passes on the pull request.

## Detailed behaviour
**Image generation (one-off, during implementation):** the engineer writes a prompt in the decided style that uses devstack's services as themes: devstack, local servers, cloud, Docker containers, n8n, Redis, Postgres, MySQL, MongoDB, Kafka, RabbitMQ, Mailpit, Vault, Keycloak, OpenFGA, Elasticsearch/Kibana, Grafana, Ollama, LiteLLM, Activepieces, Forgejo, Superset, NocoDB, and AWS/GCP/Azure emulators. The prompt asks for no text or logos. They author the image as SVG from that prompt, render it to WebP locally within the size budget (headless Chrome or ImageMagick), and commit the SVG source, the WebP and the prompt. If the result has text, logos or a busy area behind the title, they revise it. The PR shows the image for the maintainer to judge.

**Hero:**
- The image fills the hero area behind the title, tagline and buttons, cropped to cover and centred.
- A translucent overlay sits between the image and the text:
  - dark-tinted in dark mode
  - light-tinted in light mode
- The overlay is strong enough that text meets AA contrast in both modes.
- The rest of the landing page starts below the hero on the normal theme background.

**States:**
- The site is static, so there is no loading state beyond the browser loading the image.
- While the image loads, or if it never loads, the hero shows the theme background and readable text.
- The image does not animate.

## Access and permissions
The site is public and read-only; nothing changes about who can view or publish it.

## Business rules
- One image is used for both themes.
- Image format and limits: WebP, ≤ 300 KB, ≥ 1920 px wide.
- The image is decorative and never conveys information.
- No visible text in the image; service names appear only in the prompt.
- The image works under the `/devstack/` base path.

## Scope
- In scope:
  - generating and committing the hero image and its prompt
  - the hero background and theme overlay on the landing page
  - a test that enforces the image limits
- Out of scope:
  - backgrounds on docs pages or other landing page sections
  - automated or CI regeneration of the image
  - separate light and dark images
  - animation or parallax
  - logo or branding work
- Must stay unchanged:
  - landing page text, buttons, links and section order
  - docs pages generated from the README
  - the README-to-pages build, the link check and the Pages workflow triggers
  - CLI behaviour and the existing CI checks
