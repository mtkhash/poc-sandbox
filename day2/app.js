const citySelect = document.getElementById("citySelect");
const searchBtn = document.getElementById("searchBtn");
const statusMessage = document.getElementById("statusMessage");
const weatherCard = document.getElementById("weatherCard");

const weatherIcon = document.getElementById("weatherIcon");
const weatherTemp = document.getElementById("weatherTemp");
const weatherCity = document.getElementById("weatherCity");
const weatherDesc = document.getElementById("weatherDesc");
const weatherFeels = document.getElementById("weatherFeels");
const weatherHumidity = document.getElementById("weatherHumidity");
const weatherWind = document.getElementById("weatherWind");

function setStatus(message, isError = false) {
  statusMessage.textContent = message;
  statusMessage.classList.toggle("error", isError);
}

function renderWeather(data) {
  weatherIcon.src = `https://openweathermap.org/img/wn/${data.weather[0].icon}@2x.png`;
  weatherIcon.alt = data.weather[0].description;
  weatherTemp.textContent = `${Math.round(data.main.temp)}℃`;
  weatherCity.textContent = data.name;
  weatherDesc.textContent = data.weather[0].description;
  weatherFeels.textContent = `${Math.round(data.main.feels_like)}℃`;
  weatherHumidity.textContent = `${data.main.humidity}%`;
  weatherWind.textContent = `${data.wind.speed} m/s`;
  weatherCard.classList.remove("hidden");
}

async function fetchWeather(city, cityLabel) {
  if (typeof CONFIG === "undefined" || !CONFIG.WEATHER_PROXY_URL || CONFIG.WEATHER_PROXY_URL === "ここにCloud FunctionのURLを貼る") {
    setStatus("プロキシのURLが未設定です。config.example.js を config.js にコピーし、デプロイしたCloud FunctionのURLを設定してください。", true);
    return;
  }

  if (!navigator.onLine) {
    setStatus("オフラインです。ネットワーク接続を確認してください。", true);
    return;
  }

  weatherCard.classList.add("hidden");
  setStatus("読み込み中...");
  searchBtn.disabled = true;

  const url = `${CONFIG.WEATHER_PROXY_URL}?city=${encodeURIComponent(city)}`;

  try {
    const res = await fetch(url);

    if (res.status === 404) {
      setStatus(`「${cityLabel}」の天気情報が見つかりませんでした。`, true);
      return;
    }
    if (res.status === 401 || res.status === 500) {
      setStatus("サーバー側のAPIキー設定に問題があります。Cloud Function側の環境変数を確認してください。", true);
      return;
    }
    if (!res.ok) {
      setStatus(`天気情報の取得に失敗しました（エラーコード: ${res.status}）`, true);
      return;
    }

    const data = await res.json();
    setStatus("");
    renderWeather(data);
  } catch (err) {
    setStatus("通信エラーが発生しました。時間をおいて再度お試しください。", true);
  } finally {
    searchBtn.disabled = false;
  }
}

function handleSearch() {
  const option = citySelect.options[citySelect.selectedIndex];
  fetchWeather(option.value, option.text);
}

searchBtn.addEventListener("click", handleSearch);
