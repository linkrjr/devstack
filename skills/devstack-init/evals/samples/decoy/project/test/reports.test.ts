import { PostgreSqlContainer } from "@testcontainers/postgresql";
import { Client } from "pg";
import { afterAll, beforeAll, expect, it } from "vitest";

let container: Awaited<ReturnType<PostgreSqlContainer["start"]>>;
let client: Client;

beforeAll(async () => {
  container = await new PostgreSqlContainer("postgres:16").start();
  client = new Client({ connectionString: container.getConnectionUri() });
  await client.connect();
});

afterAll(async () => {
  await client.end();
  await container.stop();
});

it("stores a saved report", async () => {
  await client.query("CREATE TABLE reports (id serial primary key, title text)");
  await client.query("INSERT INTO reports (title) VALUES ('weekly')");
  const { rows } = await client.query("SELECT count(*)::int AS n FROM reports");
  expect(rows[0].n).toBe(1);
});
