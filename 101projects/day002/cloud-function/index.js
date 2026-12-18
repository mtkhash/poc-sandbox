// GCP Cloud Functions (2nd gen, Node.js) - OpenWeatherMapへのプロキシ。
// APIキーはこの関数の環境変数にだけ置き、ブラウザには一切渡さない。
exports.weatherProxy = async (req, res) => {
  res.set("Access-Control-Allow-Origin", "*");
  res.set("Access-Control-Allow-Methods", "GET");

  if (req.method === "OPTIONS") {
    res.set("Access-Control-Allow-Headers", "Content-Type");
    res.status(204).send("");
    return;
  }

  const city = req.query.city;
  if (!city) {
    res.status(400).json({ error: "city query parameter is required" });
    return;
  }

  const apiKey = process.env.OPENWEATHER_API_KEY;
  if (!apiKey) {
    res.status(500).json({ error: "OPENWEATHER_API_KEY is not configured on the server" });
    return;
  }

  const url = `https://api.openweathermap.org/data/2.5/weather?q=${encodeURIComponent(city)}&units=metric&lang=ja&appid=${apiKey}`;

  try {
    const upstream = await fetch(url);
    const data = await upstream.json();
    res.status(upstream.status).json(data);
  } catch (err) {
    res.status(502).json({ error: "Failed to reach OpenWeatherMap" });
  }
};
