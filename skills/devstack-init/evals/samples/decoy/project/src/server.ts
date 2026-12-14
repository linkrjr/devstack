import express from "express";
import { pageViews } from "./analytics";
import { config } from "./config";

const app = express();

app.get("/views/:day", async (req, res) => {
  res.json(await pageViews(req.params.day));
});

app.listen(config.port);
