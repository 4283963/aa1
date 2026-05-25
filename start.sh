#!/bin/bash
set -e

echo "=============================================="
echo "  后山泥石流·山体滑坡监测系统 - 一键启动"
echo "=============================================="
echo ""

PROJECT_DIR="$(cd "$(dirname "$0")" && pwd)"

echo "[1/3] 启动 crack-core 后端服务..."
cd "$PROJECT_DIR/crack-core"
if [ ! -f crack-core ]; then
    echo "  编译 Go 后端..."
    go build -o crack-core .
fi
./crack-core &
CORE_PID=$!
echo "  crack-core 已启动 (PID: $CORE_PID)"
sleep 1

echo ""
echo "[2/3] 启动 crack-ui 前端 (已内嵌到 crack-core)..."
echo "  前端页面: http://localhost:8080/"
echo "  API 接口: http://localhost:8080/api/"
echo "  SSE 流:   http://localhost:8080/api/stream"
echo "  喊话API:  POST http://localhost:8080/api/alert/intervene"

echo ""
echo "[3/3] 启动 crack-agent 数据采集端..."
cd "$PROJECT_DIR/crack-agent"
python3 main.py &
AGENT_PID=$!
echo "  crack-agent 已启动 (PID: $AGENT_PID)"

echo ""
echo "=============================================="
echo "  系统已全部启动!"
echo "  打开浏览器访问: http://localhost:8080/"
echo ""
echo "  停止所有服务: Ctrl+C"
echo "=============================================="

cleanup() {
    echo ""
    echo "正在停止所有服务..."
    kill $CORE_PID 2>/dev/null || true
    kill $AGENT_PID 2>/dev/null || true
    echo "已停止。"
    exit 0
}

trap cleanup SIGINT SIGTERM

wait
