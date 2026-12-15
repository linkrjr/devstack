import "dotenv/config";
import amqp from "amqplib";
import nodemailer from "nodemailer";
import { logger } from "@acme/logger";

const transport = nodemailer.createTransport({
  host: process.env.SMTP_HOST,
  port: Number(process.env.SMTP_PORT),
});

const conn = await amqp.connect(process.env.RABBITMQ_URL!);
const channel = await conn.createChannel();
await channel.assertQueue("emails");

channel.consume("emails", async (msg) => {
  if (!msg) return;
  const { to, subject, text } = JSON.parse(msg.content.toString());
  await transport.sendMail({ from: process.env.MAIL_FROM, to, subject, text });
  channel.ack(msg);
  logger.info(`sent ${subject}`);
});
