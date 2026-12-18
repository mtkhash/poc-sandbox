# day68 ステップ6: stdio の MCP サーバーに JSON-RPC を流す小さなクライアント。
#   python3 -I step6-rpc.py '<サーバーのコマンド>' '<呼び出しの JSON の配列>'
# 呼び出しは [{"method": "tools/list"}, {"method": "tools/call", "params": {...}}, ...]。応答を1行ずつ JSON で出す
import json, subprocess, sys

cmd, calls = sys.argv[1], json.loads(sys.argv[2])
p = subprocess.Popen(cmd, shell=True, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)

def send(obj):
    p.stdin.write(json.dumps(obj) + "\n"); p.stdin.flush()

def recv(i):
    while True:
        line = p.stdout.readline()
        if not line:
            raise SystemExit("サーバーが終わった")
        m = json.loads(line)
        if m.get("id") == i:
            return m

send({"jsonrpc": "2.0", "id": 0, "method": "initialize", "params": {"protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": "step6", "version": "0"}}})
recv(0)
send({"jsonrpc": "2.0", "method": "notifications/initialized"})
for i, c in enumerate(calls, 1):
    send({"jsonrpc": "2.0", "id": i, "method": c["method"], "params": c.get("params", {})})
    print(json.dumps(recv(i), ensure_ascii=False))
p.stdin.close(); p.wait(timeout=10)
