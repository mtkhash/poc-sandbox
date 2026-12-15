# day88 ステップ3: アプリの Lab.mark・mark が送る時刻を受けて、1 行 1 件の JSON でファイルに足す（localhost:9988）
# 使い方: python3 -I step3-collect.py build/step3-events.jsonl
import json, sys, time
from http.server import BaseHTTPRequestHandler, HTTPServer

out = open(sys.argv[1], "a", buffering=1)

class H(BaseHTTPRequestHandler):
    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
        body["recv"] = time.time() * 1000
        out.write(json.dumps(body, ensure_ascii=False) + "\n")
        self.send_response(204)
        self.end_headers()
    def log_message(self, *a):
        pass

HTTPServer(("127.0.0.1", 9988), H).serve_forever()
