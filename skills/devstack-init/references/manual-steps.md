# Manual steps

Setup that changes data is never run by devstack-init. The report lists each one as a command the user runs, pointed at the devstack services. This file says which commands to list.

Rules for every command:
- Source the values from the env file written in step 5 (`set -a; . ./<env file>; set +a`) or give the literal devstack value from `devstack env`. Use the project's own variable names where the project has them; `DATABASE_URL` and the rest below are devstack's names.
- Take paths, directories, bucket, queue and table names from the project's files (the findings' file:line), never from memory. State the file each came from.
- Use the project's own tooling prefix (`uv run`, `poetry run`, `bunx`, `pnpm exec`, `./mvnw`, `./gradlew`).
- A project secret never appears in a command; use the env variable.
- Commands work from the folder of the app that needs them.

## Migrations

List one command for the tool the project uses (ORM and migration config, evidence category 4):

| Tool | Command |
|---|---|
| Prisma | `npx prisma migrate deploy` (`npx prisma db push` when the project has a schema and no `migrations/` folder) |
| Drizzle | `npx drizzle-kit migrate` |
| Knex | `npx knex migrate:latest` |
| TypeORM | `npx typeorm migration:run -d <data-source file>` |
| Sequelize | `npx sequelize-cli db:migrate` |
| Django | `python manage.py migrate` |
| Alembic | `alembic upgrade head` |
| goose | `goose -dir <migrations dir> <postgres or mysql> "$DATABASE_URL" up` (`$MYSQL_URL` for mysql) |
| golang-migrate | `migrate -path <migrations dir> -database "$DATABASE_URL" up` |
| Atlas | `atlas migrate apply --dir file://<dir> --url "$DATABASE_URL"` |
| sqlc, gorm AutoMigrate, ent | the project's own migrate command or the code path that runs it; name the file |
| Flyway in Spring Boot | runs when the app starts (`spring.flyway.enabled` is on by default): `./mvnw spring-boot:run` or `./gradlew bootRun`. With the Flyway plugin only: `./mvnw flyway:migrate` or `./gradlew flywayMigrate`, with the JDBC URL, user and password from the devstack service |
| Liquibase in Spring Boot | runs at app start; with the plugin: `./mvnw liquibase:update` |

For Java, the JDBC URL is built from the devstack values: `jdbc:mysql://127.0.0.1:<mysql port>/<database>`, `jdbc:postgresql://127.0.0.1:<postgres port>/<database>`.

## Seed data

A seed script or fixture in the project is a manual step: a package script named `seed` or `db:seed`, `manage.py loaddata <fixture>`, a `seed*.sql` run with `psql "$DATABASE_URL" -f <file>` or `mysql -h 127.0.0.1 -P <port> -u root -p <database> < <file>`, `data.sql` or `import.sql` that Spring runs at start (say so), a Go `cmd/seed` main. List the project's own command, and name the file.

## Cloud resources named in infrastructure code

Terraform, CDK, SAM and Serverless define buckets, queues, topics and tables that floci does not create by itself. List one command per resource, with the name and settings from the infrastructure file. Source the env file first (it holds `AWS_ENDPOINT_URL` and the test credentials) or pass them inline.

AWS, with the AWS CLI:
- bucket: `aws --endpoint-url "$AWS_ENDPOINT_URL" s3 mb s3://<bucket>`
- queue: `aws --endpoint-url "$AWS_ENDPOINT_URL" sqs create-queue --queue-name <queue>`
- topic: `aws --endpoint-url "$AWS_ENDPOINT_URL" sns create-topic --name <topic>`
- table: `aws --endpoint-url "$AWS_ENDPOINT_URL" dynamodb create-table --table-name <table> --attribute-definitions <from the IaC> --key-schema <from the IaC> --billing-mode PAY_PER_REQUEST`
- secret: `aws --endpoint-url "$AWS_ENDPOINT_URL" secretsmanager create-secret --name <name> --secret-string <value from the user>`

Add `AWS_DEFAULT_REGION=<region>` when the project names a region. Tell the user that clients need path-style S3 addressing (`forcePathStyle` in the JS SDK, `addressing_style: path` in boto3) unless the bucket hostname form from the devstack readme works for them.

GCP (floci emulator variables from the env file):
- topic: `curl -X PUT "http://$PUBSUB_EMULATOR_HOST/v1/projects/$GOOGLE_CLOUD_PROJECT/topics/<topic>"`
- bucket: `curl -X POST "$STORAGE_EMULATOR_HOST/storage/v1/b?project=$GOOGLE_CLOUD_PROJECT" -H 'Content-Type: application/json' -d '{"name":"<bucket>"}'`

Azure: `az storage container create --name <container> --connection-string "$AZURE_STORAGE_CONNECTION_STRING"`, and the same connection string for queues (`az storage queue create`) and tables (`az storage table create`).

Applying the project's Terraform or CDK stack against the emulator is possible but needs endpoint overrides in the project's own provider config, which devstack-init does not change: say so rather than listing it.

## Other manual steps

- Kafka topics named in code or config (`NewTopic`, `spring.kafka` topic lists, `topics:` in a compose init job): `docker exec <kafka container> /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --create --topic <topic>`; the container name is the one `docker ps --filter name=kafka` shows.
- Keycloak realm, clients or users named in the project (`/realms/<name>` in an issuer URL, a `realm-export.json`): create or import the realm in the Keycloak admin UI at the `KEYCLOAK_URL` that `devstack env` prints, logging in with `KEYCLOAK_ADMIN` and `KEYCLOAK_ADMIN_PASSWORD`. devstack starts only the `master` realm.
- Ollama models the code asks for: `devstack ollama pull <model>`.
- RabbitMQ vhosts, queues or exchanges defined in a `definitions.json`: import them in the management UI at the RabbitMQ URL from `devstack status`.
