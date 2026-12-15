import { PutObjectCommand, S3Client } from "@aws-sdk/client-s3";
import { config } from "./config";

const s3 = new S3Client({
  region: config.s3.region,
  endpoint: config.s3.endpoint,
  forcePathStyle: true,
});

export async function upload(key: string, body: Buffer) {
  await s3.send(new PutObjectCommand({ Bucket: config.s3.bucket, Key: key, Body: body }));
}
