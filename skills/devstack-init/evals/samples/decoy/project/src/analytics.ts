import { createClient } from "@clickhouse/client";
import { config } from "./config";

const clickhouse = createClient({
  url: config.clickhouseUrl,
  password: config.clickhousePassword,
});

export async function pageViews(day: string) {
  const result = await clickhouse.query({
    query: "SELECT count() AS views FROM page_views WHERE day = {day:Date}",
    query_params: { day },
    format: "JSONEachRow",
  });
  return result.json();
}
