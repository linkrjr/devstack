import Redis from "ioredis";
import { config } from "./config";

export const redis = new Redis(config.redisUrl ?? "redis://localhost:6379");

export async function cached<T>(key: string, load: () => Promise<T>): Promise<T> {
  const hit = await redis.get(key);
  if (hit) return JSON.parse(hit) as T;
  const value = await load();
  await redis.set(key, JSON.stringify(value), "EX", 60);
  return value;
}
