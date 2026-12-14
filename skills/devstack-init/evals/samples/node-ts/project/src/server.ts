import express from "express";
import { cached } from "./cache";
import { listProducts } from "./db";

const app = express();

app.get("/products", async (_req, res) => {
  res.json(await cached("products", listProducts));
});

app.listen(3000);
