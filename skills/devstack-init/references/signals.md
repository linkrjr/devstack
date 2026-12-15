# Detection signals

What to look for, where, per evidence category and ecosystem, and how each signal maps to a devstack catalog service. Catalog names, versions and key names come from `devstack list` and the devstack readme; this file only says what in a project points at them.

Sections: Evidence categories, Catalog mapping, Strong and weak, Versions, Credentials and ports, Env loaders, Monorepos.

## Evidence categories

Search every category. A hit gives a finding with file and line.

1. **Dependency manifests** (read manifests, not lockfiles: a lockfile entry alone is a transitive dependency and weak).
   - Node.js/TypeScript: `package.json` `dependencies`, `devDependencies`, `optionalDependencies`, and `peerDependencies`.
   - Python: `pyproject.toml` (`[project].dependencies`, `[tool.poetry.dependencies]`, `[dependency-groups]`), `requirements*.txt`, `Pipfile`, `setup.py`, `setup.cfg`.
   - Go: `go.mod` `require` lines marked direct (no `// indirect`).
   - Java/Kotlin: `pom.xml` `<dependency>`, `build.gradle(.kts)` `implementation`, `api`, `runtimeOnly`, `compileOnly`; `testImplementation` and `<scope>test</scope>` are test-only.
2. **Env templates**: `.env.example`, `.env.sample`, `.env.template`, `.env.dist`, `env.example`, `example.env`, tracked `.env.development` or `.env.*` files, `Dockerfile` `ENV`, compose `env_file` targets that are tracked.
3. **Application config files**: Spring `application*.yml|yaml|properties` and `bootstrap.*`; Django and Python `settings.py` or `settings/*.py`, pydantic `BaseSettings` classes, `config/*.py`; Node `config/*.json|js|ts` (node-config), NestJS `ConfigModule` factories, `next.config.*`; Go `config.yaml|toml|json`, viper `SetDefault` calls, `envconfig` struct tags with `default:`.
4. **ORM and migration config**:
   - Node: `prisma/schema.prisma` (`datasource` `provider`), `drizzle.config.*` (`dialect`), `knexfile.*`, `ormconfig.*`, TypeORM `DataSource` options, `sequelize` `config/config.json`, `mikro-orm.config.*`, `migrations/`.
   - Python: Django `DATABASES`, `alembic.ini` and `alembic/env.py`, SQLAlchemy `create_engine`, `tortoise` config, `migrations/` folders.
   - Go: `sqlc.yaml` `engine`, `atlas.hcl`, `goose` or `golang-migrate` folders (`*.up.sql`), gorm `Open(...)` drivers, ent `dialect`.
   - Java/Kotlin: Flyway (`db/migration/V*__*.sql`, `flyway.conf`, `spring.flyway.*`), Liquibase (`db/changelog`), `persistence.xml`, `spring.jpa.*`.
5. **Connection strings in source**: grep the source for these schemes and for defaults after `||`, `??`, `os.environ.get(k, d)`, `os.Getenv` fallbacks and `${VAR:default}`:
   `postgres(ql)?://`, `jdbc:(postgresql|mysql|mariadb|sqlserver|oracle):`, `mysql://`, `mongodb(\+srv)?://`, `rediss?://`, `amqps?://`, `kafka://`, `smtp://`, `https?://(localhost|127\.0\.0\.1):(4566|8200|11434|9200|4317|4318|4000|8080)`, `:4566`.
6. **Compose files**: `docker-compose*.y(a)ml`, `compose*.y(a)ml`, `*.compose.y(a)ml`, in any folder. Read `services.*.image`, `environment`, `ports` (host side is the left number), `depends_on`. `compose.app.yaml` from `devstack project compose` is devstack's own output, not project evidence.
7. **CI service definitions**: `.github/workflows/*.y(a)ml` (`jobs.*.services`), `.gitlab-ci.yml` (`services:`), `.circleci/config.yml` (extra images under `docker:`), `bitbucket-pipelines.yml` (`definitions.services`), `azure-pipelines.yml`, `.travis.yml` (`services:`), `Jenkinsfile`, `cloudbuild.y(a)ml`. Read `image`, `env` and `ports` of each service.
8. **Kubernetes and Helm manifests**: `k8s/`, `kubernetes/`, `deploy/`, `manifests/`, `kustomization.y(a)ml`, `Chart.yaml` `dependencies:` (bitnami/postgresql, redis, rabbitmq, kafka, mongodb, elasticsearch, keycloak and kin), `values*.yaml` (`postgresql:`, `redis:` blocks), manifests with `kind: StatefulSet|Deployment` whose `image` is a service image, and ConfigMaps or Secrets naming connection URLs (secret values stay redacted).
9. **Infrastructure as code**:
   - Terraform `*.tf`: `provider "aws|google|azurerm"`; `aws_s3_bucket`, `aws_sqs_queue`, `aws_sns_topic`, `aws_dynamodb_table`, `aws_lambda_function`, `aws_secretsmanager_secret`, `google_storage_bucket`, `google_pubsub_topic`, `azurerm_storage_account`; engines in `aws_db_instance`/`aws_rds_cluster` (`engine`, `engine_version`), `aws_elasticache_cluster`/`aws_elasticache_replication_group` (`engine = "redis"`), `aws_mq_broker` (`engine_type = "RabbitMQ"`), `aws_msk_cluster`, `aws_elasticsearch_domain`.
   - CDK: `aws-cdk-lib` or `@aws-cdk/*` and constructs such as `new s3.Bucket`, `new sqs.Queue`, `new dynamodb.Table`; `cdk.json`.
   - SAM: `template.y(a)ml` with `Transform: AWS::Serverless` and `AWS::S3::Bucket`, `AWS::SQS::Queue`, `AWS::DynamoDB::Table`; `samconfig.toml`.
   - Serverless: `serverless.y(a)ml` with `provider.name: aws` and `resources:` blocks, plugins such as `serverless-offline`.
   Resource names (bucket, queue, table) are recorded with file and line: they are the manual-step material later.

Not evidence: README or docs prose (weak), `node_modules`, `vendor`, build output, `.git`, virtualenvs.

## Catalog mapping

A signal below, in any ecosystem, is strong unless the Strong and weak section says otherwise. Names in backticks are package names, import paths, image names or config keys.

| Catalog service | Node.js/TypeScript | Python | Go | Java/Kotlin (Spring) | Schemes, images, config |
|---|---|---|---|---|---|
| `postgres` | `pg`, `pg-promise`, `postgres`, `slonik`, `@mikro-orm/postgresql`, `drizzle-orm/node-postgres`, prisma `provider = "postgresql"`, typeorm `type: "postgres"`, knex `client: "pg"`, sequelize `dialect: "postgres"` | `psycopg`, `psycopg2(-binary)`, `asyncpg`, `pg8000`, Django `django.db.backends.postgresql`, SQLAlchemy `postgresql+...` | `github.com/lib/pq`, `github.com/jackc/pgx`, `gorm.io/driver/postgres`, `uptrace/bun/driver/pgdriver`, sqlc `engine: postgresql` | `org.postgresql:postgresql`, `r2dbc-postgresql`, `jdbc:postgresql:` | `postgres://`, `postgresql://`, image `postgres`, `postgis/postgis`, `bitnami/postgresql`; `spring.datasource.url`; `PGHOST` |
| `mysql` | `mysql2`, `mysql`, prisma `provider = "mysql"`, typeorm `type: "mysql"`, knex `client: "mysql2"` | `mysqlclient`, `PyMySQL`, `mysql-connector-python`, Django `django.db.backends.mysql`, SQLAlchemy `mysql+...` | `github.com/go-sql-driver/mysql`, `gorm.io/driver/mysql` | `com.mysql:mysql-connector-j`, `mysql:mysql-connector-java`, `jdbc:mysql:` | `mysql://`, image `mysql`, `bitnami/mysql` |
| `mongodb` | `mongodb`, `mongoose`, prisma `provider = "mongodb"` | `pymongo`, `motor`, `mongoengine`, `beanie` | `go.mongodb.org/mongo-driver` | `spring-boot-starter-data-mongodb`, `mongodb-driver-*`, `spring.data.mongodb.*` | `mongodb://`, `mongodb+srv://` (hosted: the URL is a secret), image `mongo`. devstack's mongodb is single node, no replica set: warn when the URL has `replicaSet=` or the code uses transactions |
| `redis` | `redis`, `ioredis`, `@redis/client`, `bullmq`, `bull`, `connect-redis`, `@nestjs/bull*` | `redis`, `aioredis`, `django-redis`, `rq`, `celery[redis]`, `fakeredis` is test-only | `github.com/redis/go-redis`, `github.com/go-redis/redis`, `gomodule/redigo`, `redis/rueidis` | `spring-boot-starter-data-redis`, `jedis`, `lettuce-core`, `redisson`, `spring.data.redis.*` | `redis://`, `rediss://`, image `redis`, `bitnami/redis` |
| `rabbitmq` | `amqplib`, `amqp-connection-manager`, `rascal`, `@golevelup/nestjs-rabbitmq` | `pika`, `aio-pika`, `kombu`, `celery` with an `amqp://` broker URL | `github.com/rabbitmq/amqp091-go`, `github.com/streadway/amqp`, `wagslane/go-rabbitmq` | `spring-boot-starter-amqp`, `com.rabbitmq:amqp-client`, `spring.rabbitmq.*` | `amqp://`, `amqps://`, image `rabbitmq` |
| `kafka` | `kafkajs`, `node-rdkafka`, `@confluentinc/kafka-javascript` | `kafka-python`, `aiokafka`, `confluent-kafka` | `github.com/segmentio/kafka-go`, `github.com/IBM/sarama`, `github.com/Shopify/sarama`, `confluent-kafka-go`, `twmb/franz-go` | `spring-kafka`, `org.apache.kafka:kafka-clients`, `spring.kafka.*` | `bootstrap.servers`, `KAFKA_BROKERS`, images `apache/kafka`, `bitnami/kafka`, `confluentinc/cp-kafka` (devstack's kafka is KRaft: a ZooKeeper service in the same compose file is not needed and is not proposed) |
| `mailpit` | `nodemailer` (SMTP transport), `emailjs` | Django `EMAIL_HOST`, `smtplib` with a configured host, `aiosmtplib`, `flask-mail` | `net/smtp` or `github.com/wneessen/go-mail`/`gopkg.in/gomail.v2` with a configured host | `spring-boot-starter-mail`, `spring.mail.host`, `jakarta.mail` | `smtp://`, `SMTP_HOST`/`MAIL_HOST` with a value, image `axllent/mailpit`. The client dependency alone, with no SMTP host or port anywhere, is weak. MailHog, MailCatcher and MailDev images are unsupported (say Mailpit speaks the same SMTP) |
| `elk` | `@elastic/elasticsearch`, `@nestjs/elasticsearch`, `winston-elasticsearch` | `elasticsearch`, `elasticsearch-dsl`, `django-elasticsearch-dsl`, `elastic-transport` | `github.com/elastic/go-elasticsearch`, `olivere/elastic` | `spring-boot-starter-data-elasticsearch`, `elasticsearch-rest-client`, `co.elastic.clients:elasticsearch-java` | image `elasticsearch`, `logstash`, `kibana`, `docker.elastic.co/*`, port 9200 or 5044. OpenSearch is unsupported |
| `vault` | `node-vault`, `@hashicorp/vault*` | `hvac` | `github.com/hashicorp/vault/api` | `spring-cloud-starter-vault-config`, `spring.cloud.vault.*` | `VAULT_ADDR`, image `hashicorp/vault`, `vault`, Terraform `provider "vault"` |
| `forgejo` | | | | | image `forgejo`, `codeberg.org/forgejo/forgejo`. Gitea is unsupported |
| `ollama` | `ollama`, `@langchain/ollama`, `ollama-ai-provider` | `ollama`, `langchain-ollama`, `llama-index-llms-ollama` | `github.com/ollama/ollama/api`, `langchaingo/llms/ollama` | `spring-ai-ollama*`, `langchain4j-ollama` | `OLLAMA_HOST`, `localhost:11434`, image `ollama/ollama`; model names from `ollama pull <m>`, `model="<m>"` beside the client, `spring.ai.ollama.chat.model` go to `models:` |
| `litellm` | | `litellm` | | | image `ghcr.io/berriai/litellm`, `litellm_config.y(a)ml`, an OpenAI client whose base URL is `localhost:4000` or `LITELLM_*`. A plain `openai` SDK is a hosted API client, not litellm |
| `keycloak` | `keycloak-js`, `keycloak-connect`, `@keycloak/keycloak-admin-client`, `nest-keycloak-connect` | `python-keycloak`, `django-allauth` with the keycloak provider, `mozilla-django-oidc` with a `/realms/` URL | `github.com/Nerzal/gocloak`, `coreos/go-oidc` with a `/realms/` issuer | `keycloak-spring-boot-starter`, `keycloak-admin-client`, `issuer-uri` or `jwk-set-uri` containing `/realms/` | image `quay.io/keycloak/keycloak`, `jboss/keycloak`, `KC_*`. A generic OIDC issuer (Auth0, Okta, Cognito) is not keycloak. The realm named in the URL is created by hand later; devstack starts only `master` |
| `openfga` | `@openfga/sdk` | `openfga-sdk` | `github.com/openfga/go-sdk` | `dev.openfga:openfga-sdk` | image `openfga/openfga`, `FGA_API_URL` |
| `nocodb` | `nocodb-sdk` | | | | image `nocodb/nocodb`, `NC_DB` |
| `superset` | | `apache-superset` | | | image `apache/superset` |
| `lgtm` | `@opentelemetry/exporter-*-otlp-*`, `@opentelemetry/exporter-metrics-otlp-*`, `@opentelemetry/exporter-logs-otlp-*` | `opentelemetry-exporter-otlp*` | `go.opentelemetry.io/otel/exporters/otlp/*` | `io.opentelemetry:opentelemetry-exporter-otlp`, `micrometer-registry-otlp`, OpenTelemetry Java agent, `management.otlp.*` | `OTEL_EXPORTER_OTLP_ENDPOINT`, `:4317`, `:4318`, images `grafana/otel-lgtm`, `grafana/grafana`, `grafana/loki`, `grafana/tempo`, `prom/prometheus`, `otel/opentelemetry-collector*`. The OTel API/SDK without an exporter, and Prometheus client libraries that only expose `/metrics`, are weak. Jaeger and Zipkin exporters are unsupported |
| `floci` (AWS) | `aws-sdk`, `@aws-sdk/*`, `aws-cdk-lib` is IaC | `boto3`, `botocore`, `aioboto3`, `moto` is test-only | `github.com/aws/aws-sdk-go`, `github.com/aws/aws-sdk-go-v2/*` | `software.amazon.awssdk:*`, `com.amazonaws:aws-java-sdk-*`, `spring-cloud-aws*` | `AWS_ENDPOINT_URL`, `AWS_*` variables, `:4566`, Terraform/CDK/SAM/Serverless AWS resources |
| `floci` (GCP) | `@google-cloud/*`, `firebase-admin` | `google-cloud-*` | `cloud.google.com/go/*` | `com.google.cloud:*`, `spring-cloud-gcp-*` | `*_EMULATOR_HOST`, `provider "google"` |
| `floci` (Azure) | `@azure/storage-*`, `@azure/service-bus`, `@azure/data-tables` | `azure-storage-blob`, `azure-servicebus`, `azure-data-tables` | `github.com/Azure/azure-sdk-for-go/*` | `com.azure:*`, `azure-spring-boot-*` | `AZURE_STORAGE_CONNECTION_STRING`, `UseDevelopmentStorage=true`, `provider "azurerm"` |

Mapping rules:

- Match on the name in the project. A similar product is a different service: MariaDB, OpenSearch, Redpanda, MinIO, Memcached, ClickHouse, Cassandra, CockroachDB, DynamoDB Local and Gitea have no catalog entry and are reported as unsupported with their evidence.
- A local stand-in for a cloud API (LocalStack, Moto server, Azurite, `fake-gcs-server`, the Pub/Sub or Firestore emulators) is not unsupported: it is the project's current emulator for a cloud floci covers. List it as evidence beside the cloud SDK finding that proposes `floci`.
- `floci` runs one cloud per stack. Evidence for two clouds: propose the cloud whose SDK the app code imports directly, list the other as a decision for the user in Warnings.
- Floci sub-options: `cloud` from the table row. `regions` from a region the project names (`AWS_DEFAULT_REGION`, `provider "aws" { region }`, `region_name=`): set `regions: [<project region>, <default second>]` per the readme rules only when the project region is not the default `us-east-1`; with two distinct regions in use, also `multi_region: true`.
- `database: postgres` for keycloak, openfga, nocodb or superset only when the evidence shows that service on postgres (`KC_DB=postgres`, `OPENFGA_DATASTORE_ENGINE=postgres`, `NC_DB=pg`), and then `postgres` is in the stack.
- Terraform or Helm `engine`/`image` for a database, cache or broker maps through the same rows (`engine = "postgres"` is `postgres`, `engine = "redis"` is `redis`, `engine_type = "RabbitMQ"` is `rabbitmq`).
- Third-party hosted APIs (Stripe, Twilio, SendGrid, hosted LLM APIs, Auth0) are not backing services: they are not findings and not unsupported.

## Strong and weak

Strong: a direct dependency on a client or driver in a non-test scope; a connection string or URL naming the service (with or without a value for host and port); the service in a compose, CI, Kubernetes, Helm or infrastructure-code definition.

Weak, listed with evidence and kept out of the stack, its versions, credentials and ports:
- a variable name alone: no value, or a value that names no service (`CACHE_URL=`, `CACHE_URL=changeme`), with no driver, URL or definition behind it;
- a dependency in test scope or `devDependencies` that is used only under test folders, and any testcontainers dependency or module (`testcontainers`, `@testcontainers/*`, `org.testcontainers:*`, `testcontainers-go/modules/*`) together with the image names it pulls;
- commented-out config (`#`, `//`, `<!-- -->`, a commented compose block);
- a lockfile-only dependency, a README or docs mention, a generic OTel API without an exporter, a mail client with no SMTP settings.

When a service has both strong and weak findings, it is proposed on the strong ones, and the weak ones are listed under it for completeness.

## Versions

The service's version comes from strong evidence only: `image: postgres:15-alpine` gives `15`, `engine_version = "15.4"` gives `15.4`, a Helm `image.tag`, a CI `services` image. Drop variant suffixes (`-alpine`, `-bookworm`, `-management`). `latest`, no tag, ranges and driver versions name no version. Compare versions numerically per dot-part (`15.4` over `15`, `8.4` over `8.0`) to find the highest. Quote versions in `devstack.yaml`. Services with a fixed catalog image set (floci, lgtm, litellm and the other web-UI services) take a version only when the evidence names the same product's image tag.

## Credentials and ports

Take values only from committed local config, on a local address (see Secrets in SKILL.md): connection URLs, compose `environment` and `ports`, CI service `env` and `ports`, Spring `application*.yml|properties`, Django `DATABASES`, committed env templates and tracked env files. Map them to devstack keys:

| Service | Credential keys | Port keys |
|---|---|---|
| `postgres` | `user`, `password`, `database` | `postgres` (`reader` with `replica`) |
| `mysql` | `password`, `database` (user is fixed `root`) | `mysql` (`reader`) |
| `mongodb` | `user`, `password` | `mongodb` |
| `redis` | none | `redis` |
| `rabbitmq` | `user`, `password` | `amqp` |
| `mailpit` | none | `smtp` |
| `kafka` | none | `broker` |
| `elk` | `password` | `logstash` |
| `vault` | `token` | none |
| `keycloak` | `user`, `password` | none |
| `lgtm` | `user`, `password` | `otlp_grpc`, `otlp_http` |
| `floci` (AWS) | `access_key_id`, `secret_access_key` | none |

A compose port mapping `"5433:5432"` hard-codes host port 5433. A compose, CI or Kubernetes file that names a user or password for a local service counts as committed local config. Credentials found only for a non-local host are secrets and are not copied.

## Env loaders

The env file target is the file the project's own code loads. Find it in the code, then use the first row that matches:

| Signal | File |
|---|---|
| `dotenv.config({ path })`, `load_dotenv(path)`, `godotenv.Load(path)`, `env_file=` in pydantic-settings, `read_env(path)` | the path named there |
| Next.js, Vite, Nuxt, Create React App, Remix | `.env.local` |
| `dotenv`, NestJS `ConfigModule`, `python-dotenv`, `django-environ`, pydantic-settings, `godotenv`, `viper` with `AutomaticEnv` and a `.env` file | `.env` |
| Spring Boot, plain Go or Python reading `os.Getenv`/`os.environ`, nothing that loads a file | `.env.devstack` |

If the chosen file exists, write `.env.devstack` instead. Never overwrite either. A project with no env loader loads `.env.devstack` by exporting it: `set -a; . ./.env.devstack; set +a`.

## Monorepos

Workspace markers: `package.json` `workspaces`, `pnpm-workspace.yaml`, `turbo.json`, `nx.json`, `lerna.json`, `go.work` or several `go.mod` files, Maven `<modules>`, Gradle `settings.gradle(.kts)` `include`, `[tool.uv.workspace]` or several `pyproject.toml` or `requirements.txt` under `apps/*`, `services/*`, `packages/*`. An app is a workspace member with an entrypoint, a `Dockerfile` or a start script; a library package belongs to the apps that depend on it (workspace dependency, `replace` directive, module dependency). One root-level compose, CI, Helm or IaC file serves every app: attribute its findings by the app that holds the matching driver or config, and to all apps when none does.
