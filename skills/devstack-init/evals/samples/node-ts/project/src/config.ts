import dotenv from "dotenv";

dotenv.config();

export const config = {
  pg: {
    host: process.env.PG_HOST ?? "localhost",
    port: Number(process.env.PG_PORT ?? 5432),
    user: process.env.PG_USER,
    password: process.env.PG_PASSWORD,
    database: process.env.PG_DATABASE,
  },
  redisUrl: process.env.REDIS_URL,
  s3: {
    bucket: process.env.S3_BUCKET,
    region: process.env.S3_REGION ?? "us-east-1",
    endpoint: process.env.AWS_ENDPOINT_URL,
  },
  stripeKey: process.env.STRIPE_SECRET_KEY,
};
