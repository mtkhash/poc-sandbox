// AWS Lambda (Node.js) - OpenWeatherMapへのプロキシ。
// APIキーはこの関数の環境変数にだけ置き、ブラウザには一切渡さない。
// CORSはコード側ではなく、Function URLのCORS設定（デプロイコマンド側）で処理する。
exports.handler = async (event) => {
  const city = event.queryStringParameters?.city;
  if (!city) {
    return jsonResponse(400, { error: "city query parameter is required" });
  }

  const apiKey = process.env.OPENWEATHER_API_KEY;
  if (!apiKey) {
    return jsonResponse(500, { error: "OPENWEATHER_API_KEY is not configured on the server" });
  }

  const url = `https://api.openweathermap.org/data/2.5/weather?q=${encodeURIComponent(city)}&units=metric&lang=ja&appid=${apiKey}`;

  try {
    const upstream = await fetch(url);
    const data = await upstream.json();
    return jsonResponse(upstream.status, data);
  } catch (err) {
    return jsonResponse(502, { error: "Failed to reach OpenWeatherMap" });
  }
};

function jsonResponse(statusCode, body) {
  return {
    statusCode,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  };
}
