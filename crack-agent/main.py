import json
import random
import threading
import time
import urllib.request
import urllib.error
from datetime import datetime, timezone
from http.server import HTTPServer, BaseHTTPRequestHandler

CONFIG = {
    "server_url": "http://localhost:8080/api/crack",
    "interval_seconds": 5,
    "broadcast_port": 9090,
    "sensors": [
        {"id": "S001", "name": "后山北坡监测点A", "base_width": 0.5, "trend": "stable"},
        {"id": "S002", "name": "后山北坡监测点B", "base_width": 1.2, "trend": "widening"},
        {"id": "S003", "name": "后山南坡监测点C", "base_width": 0.3, "trend": "stable"},
        {"id": "S004", "name": "后山南坡监测点D", "base_width": 2.1, "trend": "widening"},
        {"id": "S005", "name": "后山东坡监测点E", "base_width": 0.8, "trend": "fluctuating"},
    ],
}

sensor_state = {}


def init_sensors():
    for s in CONFIG["sensors"]:
        sensor_state[s["id"]] = {
            "name": s["name"],
            "base_width": s["base_width"],
            "trend": s["trend"],
            "current_width": s["base_width"],
        }


def tick_width(sensor_id):
    state = sensor_state[sensor_id]
    base = state["base_width"]
    trend = state["trend"]
    current = state["current_width"]

    noise = random.uniform(-0.03, 0.03)

    if trend == "stable":
        new_width = base + noise
        new_width = max(0.0, new_width)
    elif trend == "widening":
        increment = random.uniform(0.01, 0.08)
        new_width = current + increment + noise
        new_width = max(0.0, new_width)
    elif trend == "fluctuating":
        delta = random.uniform(-0.15, 0.15)
        new_width = base + delta
        new_width = max(0.0, new_width)
    else:
        new_width = base + noise

    state["current_width"] = round(new_width, 3)
    return state["current_width"]


def build_payload(sensor_id):
    state = sensor_state[sensor_id]
    return {
        "sensor_id": sensor_id,
        "sensor_name": state["name"],
        "crack_width": tick_width(sensor_id),
        "timestamp": datetime.now(timezone.utc).isoformat(),
    }


def send_data(payload):
    data = json.dumps(payload).encode("utf-8")
    req = urllib.request.Request(
        CONFIG["server_url"],
        data=data,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=5) as resp:
            print(
                f"[{datetime.now().strftime('%H:%M:%S')}] {payload['sensor_id']} "
                f"({payload['sensor_name']}) 裂缝宽度={payload['crack_width']:.3f}mm  "
                f"-> HTTP {resp.status}"
            )
    except urllib.error.HTTPError as e:
        print(
            f"[{datetime.now().strftime('%H:%M:%S')}] {payload['sensor_id']} 发送失败: HTTP {e.code}"
        )
    except urllib.error.URLError as e:
        print(
            f"[{datetime.now().strftime('%H:%M:%S')}] {payload['sensor_id']} 连接失败: {e.reason}"
        )


class BroadcastHandler(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/broadcast":
            self.send_error(404, "Not Found")
            return

        content_length = int(self.headers.get("Content-Length", 0))
        body = self.rfile.read(content_length)

        try:
            data = json.loads(body)
        except json.JSONDecodeError:
            self.send_error(400, "Bad JSON")
            return

        sensor_id = data.get("sensor_id", "UNKNOWN")
        sensor_name = data.get("sensor_name", "未知监测点")

        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(b'{"status":"ok"}')

        now_str = datetime.now().strftime("%H:%M:%S")
        print()
        print("=" * 60)
        print(f"  🔊 【现场大喇叭喊话系统】 {now_str}")
        print(f"  📡 触发监测点: {sensor_id} - {sensor_name}")
        print("=" * 60)
        print()
        print("  🚨 正在播放撤离广播 ——")
        print()
        print("  各位村民请注意！各位村民请注意！")
        print("  后山监测到山体裂缝持续扩大，存在泥石流和滑坡风险！")
        print("  请立即撤离家中，转移到安全区域！")
        print("  请立即撤离家中，转移到安全区域！")
        print("  请携带贵重物品，照顾老人和儿童，沿指定路线撤离！")
        print()
        print("=" * 60)
        print()

    def log_message(self, format, *args):
        pass


def run_broadcast_server():
    server = HTTPServer(("0.0.0.0", CONFIG["broadcast_port"]), BroadcastHandler)
    print(f"[喇叭] 现场大喇叭服务已启动，监听端口 {CONFIG['broadcast_port']}")
    server.serve_forever()


def main():
    init_sensors()
    print("=== 裂缝监测 Agent 启动 ===")
    print(f"目标服务器: {CONFIG['server_url']}")
    print(f"采集间隔: {CONFIG['interval_seconds']} 秒")
    print(f"喇叭端口: {CONFIG['broadcast_port']}")
    print(f"监测点数量: {len(CONFIG['sensors'])}")
    for s in CONFIG["sensors"]:
        print(f"  {s['id']} - {s['name']} (初始={s['base_width']}mm, 趋势={s['trend']})")
    print("=" * 30)

    broadcast_thread = threading.Thread(target=run_broadcast_server, daemon=True)
    broadcast_thread.start()

    try:
        while True:
            for s in CONFIG["sensors"]:
                payload = build_payload(s["id"])
                send_data(payload)
            time.sleep(CONFIG["interval_seconds"])
    except KeyboardInterrupt:
        print("\nAgent 已停止。")


if __name__ == "__main__":
    main()
