import "dotenv/config";

// const redis = new Redis("redis://localhost:6379");

export const config = {
  port: Number(process.env.PORT ?? 3100),
  cacheUrl: process.env.CACHE_URL,
  clickhouseUrl: process.env.CLICKHOUSE_URL ?? "http://localhost:8123",
  clickhousePassword: process.env.CLICKHOUSE_PASSWORD,
};
