import { Pool } from "pg";
import { config } from "./config";

export const pool = new Pool(config.pg);

export async function listProducts() {
  const { rows } = await pool.query("SELECT id, sku, name FROM \"Product\" ORDER BY id");
  return rows;
}
