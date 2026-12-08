const express = require('express');

const app = express();
const startedAt = new Date().toISOString();

app.get('/healthz', (_req, res) => {
  res.json({ ok: true, express: require('express/package.json').version, startedAt });
});

const port = process.env.PORT || 8080;
app.listen(port, () => {
  console.log(`listening on ${port}`);
});
