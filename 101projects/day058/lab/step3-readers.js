// day58 ステップ3: ほかの人たち（load0002〜）のタイムラインの読み取りを、決まった速さで流し続ける（書く人とは別）
//   k6 run -e RATE=200 -e USERS=50 -e DURATION=300s step3-readers.js
import http from "k6/http";

const GO = __ENV.GO || "http://127.0.0.1:8101";
const USERS = Number(__ENV.USERS || 50);
export const options = {
  scenarios: {
    read: { executor: "constant-arrival-rate", rate: Number(__ENV.RATE || 200), timeUnit: "1s", duration: __ENV.DURATION || "300s", preAllocatedVUs: 20 },
  },
  setupTimeout: "120s",
};

export function setup() {
  const tokens = [];
  for (let i = 2; i < 2 + USERS; i++) {
    const name = `load${String(i).padStart(4, "0")}`;
    const r = http.post(`${GO}/tokens`, JSON.stringify({ name, password: "load-password-day57-xyz" }), { headers: { "Content-Type": "application/json" } });
    if (r.status !== 200) throw new Error(`login ${name}: ${r.status}`);
    tokens.push(r.json("accessToken"));
  }
  return { tokens };
}

export default function (data) {
  const t = data.tokens[Math.floor(Math.random() * data.tokens.length)];
  http.get(`${GO}/timeline`, { headers: { Authorization: `Bearer ${t}` } });
}
