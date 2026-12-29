# Hero background prompt

Generator: Claude (Anthropic), authoring the image as SVG by hand. No image-generation service, no API key.

Rendering: `hero-background.svg` is rendered once with headless Chrome to a 2400x1200 PNG, then encoded with
`cwebp` to `hero-background.webp` (WebP, at most 300 KB, at least 1920 px wide; `bun test` enforces this).
The build and the Pages workflow never regenerate it.

## Prompt (exact)

```text
Wide hero background for the landing page of devstack, a command-line tool that starts a project's
backing services as Docker containers on a developer's laptop. Abstract isometric tech illustration,
2400x1200, landscape.

Subject: local servers, Docker containers and cloud, working together. Isometric server racks with
glowing slot lights, stacked shipping-container style Docker containers, database cylinders, and flat
floating clouds above them. Glowing data lines run at 30 degrees along the isometric axes between the
clouds, the racks, the containers and the databases, with small light packets travelling along them.
Everything stands on translucent isometric floor slabs with a faint grid.

The objects stand for the services devstack runs, as pure shapes: Postgres, MySQL, MongoDB and Redis
(database cylinders); Kafka, RabbitMQ and Mailpit (queue and mail racks); Vault, Keycloak and OpenFGA
(secrets and identity); Elasticsearch, Kibana and Grafana (observability); Forgejo, NocoDB and Superset
(developer tools); Ollama and LiteLLM (AI models); n8n and Activepieces (workflow automation); and the
AWS, GCP and Azure emulators (the clouds).

Style: deep navy, indigo and violet palette with electric blue and cyan glow accents, soft gradients,
subtle depth, clean vector shapes. Darker and calmer in the centre, where the page title sits; the
detail is on the left and right sides and fades toward the middle.

Strictly no text, no letters, no numbers, no logos and no brand marks anywhere in the image.
```

## Constraints checked on the result

- No `<text>`, `<tspan>`, `<image>` or font elements in the SVG; no readable glyphs or logos.
- Deep blues and purples; the centre is the quietest area so the hero title stays readable.
- One image serves both light and dark themes; the page overlay handles contrast.
