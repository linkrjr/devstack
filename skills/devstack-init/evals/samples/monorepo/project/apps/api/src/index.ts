import "dotenv/config";
import express from "express";
import { drizzle } from "drizzle-orm/node-postgres";
import { Pool } from "pg";
import Redis from "ioredis";
import { logger } from "@acme/logger";

const db = drizzle(new Pool({ connectionString: process.env.DATABASE_URL }));
const redis = new Redis(process.env.REDIS_URL!);

const app = express();
app.get("/health", async (_req, res) => {
  await redis.ping();
  res.json({ ok: true, db: typeof db });
});

app.listen(Number(process.env.PORT ?? 4000), () => logger.info("api up"));
