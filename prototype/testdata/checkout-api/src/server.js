// Illustrative entry point. The analyzer reads the dependency manifest, not this
// file; it exists only so the fixture looks like a real repository.
const express = require("express");

const app = express();
app.get("/healthz", (_req, res) => res.json({ ok: true }));

app.listen(3000);
