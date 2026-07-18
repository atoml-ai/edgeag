#!/bin/bash

# edgeag - Build, Run, Debug Script (Linux/macOS)
# Edge agent client for centag

set -euo pipefail

# Go module proxy (China mirror)
export GOPROXY=${GOPROXY:-https://goproxy.cn,direct}

# Colors
readonly RED='\033[0;31m'
readonly GREEN='\033[0;32m'
readonly YELLOW='\033[1;33m'
readonly BLUE='\033[0;34m'
readonly CYAN='\033[0;36m'
readonly NC='\033[0m'

# Project config
readonly PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly BIN_DIR="${PROJECT_ROOT}/bin"
readonly HTTP_BIN="${BIN_DIR}/edgeag"
readonly TUI_BIN="${BIN_DIR}/edgeag-tui"
readonly DEFAULT_HTTP_PORT=20070
readonly DEFAULT_CENTAG_URL="http://127.0.0.1:20060"

cd "$PROJECT_ROOT" || exit 1

# Allow Go to automatically download required toolchain
export GOTOOLCHAIN=auto

# Add Go bin to PATH
if command -v go >/dev/null 2>&1; then
    export PATH="$PATH:$(go env GOPATH)/bin"
fi

# 版本号
EDGEAG_VERSION=""
if command -v git >/dev/null 2>&1; then
    EDGEAG_VERSION=$(git describe --tags --abbrev=0 2>/dev/null || true)
fi
if [ -z "$EDGEAG_VERSION" ]; then
    EDGEAG_VERSION="v1.0-dev"
fi
VERSION=$(date '+%Y%m%d-%H%M%S')
BUILD_TIME=$(date '+%Y-%m-%d %H:%M:%S')

# ── 工具函数 ──────────────────────────────────────────────────────────────────

print_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[OK]${NC} $1"
}

print_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check Go
check_go() {
    if ! command -v go >/dev/null 2>&1; then
        print_error "Go not installed, visit https://go.dev/dl/"
        exit 1
    fi
}

# Kill port
kill_port() {
    local port=$1
    local pids=""
    local found=0

    if [ -z "$port" ]; then
        print_error "Port number required"
        return 1
    fi

    print_info "Checking port $port for running processes..."

    # 方法1: 使用 lsof (最可靠)
    if command -v lsof >/dev/null 2>&1; then
        pids=$(lsof -ti ":$port" 2>/dev/null || true)

        if [ -n "$pids" ]; then
            print_warn "Found processes on port $port (lsof): $pids"
            found=1

            # 尝试正常终止
            for pid in $pids; do
                if kill -0 "$pid" 2>/dev/null; then
                    print_info "Sending TERM signal to PID $pid..."
                    kill -TERM "$pid" 2>/dev/null || true
                fi
            done

            # 等待进程退出
            sleep 2

            # 检查是否还存活,强制杀死
            for pid in $pids; do
                if kill -0 "$pid" 2>/dev/null; then
                    print_warn "Process $pid still alive, forcing kill..."
                    kill -9 "$pid" 2>/dev/null || true
                fi
            done

            sleep 1
        fi
    fi

    # 方法2: 使用 fuser
    if [ $found -eq 0 ] && command -v fuser >/dev/null 2>&1; then
        pids=$(fuser "$port/tcp" 2>/dev/null || true)
        if [ -n "$pids" ]; then
            print_warn "Found processes on port $port (fuser): $pids"
            found=1
            kill -9 $pids 2>/dev/null || true
            sleep 1
        fi
    fi

    # 最终验证
    if command -v lsof >/dev/null 2>&1; then
        local remaining
        remaining=$(lsof -ti ":$port" 2>/dev/null || true)
        if [ -n "$remaining" ]; then
            print_error "Failed to kill all processes on port $port: $remaining"
            return 1
        fi
    fi

    if [ $found -eq 1 ]; then
        print_success "Port $port cleaned successfully"
    else
        print_info "No processes found on port $port"
    fi

    return 0
}

# ── 构建 ──────────────────────────────────────────────────────────────────────

build() {
    local target="${1:-all}"

    check_go

    print_info "Building edgeag (target: $target)..."

    mkdir -p "$BIN_DIR"

    case "$target" in
        http|server|be)
            print_info "Building HTTP server..."
            if go build -o "$HTTP_BIN" ./cmd/ai-assistant; then
                print_success "HTTP server built: $HTTP_BIN"
            else
                print_error "HTTP server build failed"
                exit 1
            fi
            ;;
        tui|client)
            print_info "Building TUI client..."
            if go build -o "$TUI_BIN" ./cmd/tui; then
                print_success "TUI client built: $TUI_BIN"
            else
                print_error "TUI client build failed"
                exit 1
            fi
            ;;
        all)
            print_info "Building all targets..."
            if go build -o "$HTTP_BIN" ./cmd/ai-assistant; then
                print_success "HTTP server built: $HTTP_BIN"
            else
                print_error "HTTP server build failed"
                exit 1
            fi
            if go build -o "$TUI_BIN" ./cmd/tui; then
                print_success "TUI client built: $TUI_BIN"
            else
                print_error "TUI client build failed"
                exit 1
            fi
            print_success "All targets built successfully"
            ;;
        *)
            print_error "Unknown build target: '$target'"
            echo "Supported targets: all, http, tui"
            exit 1
            ;;
    esac
}

# ── 构建前端 ──────────────────────────────────────────────────────────────────

webui() {
    local webui_dir="$PROJECT_ROOT/web"

    if [ ! -f "$webui_dir/package.json" ]; then
        print_error "web/package.json not found"
        exit 1
    fi

    print_info "Building webui..."
    cd "$webui_dir"

    if [ ! -d "node_modules" ]; then
        print_info "Installing npm dependencies..."
        if ! npm install; then
            print_error "npm install failed"
            exit 1
        fi
    fi

    if npm run build; then
        print_success "Webui built: $webui_dir/static/"
    else
        print_error "Webui build failed"
        exit 1
    fi

    cd "$PROJECT_ROOT"
}

# ── 运行 ──────────────────────────────────────────────────────────────────────

run() {
    local target="${1:-http}"
    local port="${2:-$DEFAULT_HTTP_PORT}"
    local centag_url="${3:-$DEFAULT_CENTAG_URL}"

    case "$target" in
        http|server|be)
            if [ ! -f "$HTTP_BIN" ]; then
                print_info "HTTP server not found, building..."
                build http
            fi
            print_info "Starting edgeag HTTP server on port $port..."
            echo ""
            echo -e "${GREEN}API Endpoint:${NC} http://127.0.0.1:$port"
            echo -e "${GREEN}Health Check:${NC} http://127.0.0.1:$port/healthz"
            echo ""
            exec "$HTTP_BIN" -port "$port" -centag-url "$centag_url"
            ;;
        tui|client)
            if [ ! -f "$TUI_BIN" ]; then
                print_info "TUI client not found, building..."
                build tui
            fi
            print_info "Starting edgeag TUI client..."
            exec "$TUI_BIN" "$@"
            ;;
        daemon|bg)
            if [ ! -f "$HTTP_BIN" ]; then
                print_info "HTTP server not found, building..."
                build http
            fi
            print_info "Starting edgeag HTTP server in background..."
            "$HTTP_BIN" -port "$port" -centag-url "$centag_url" &
            local pid=$!
            echo "$pid" > "$BIN_DIR/edgeag.pid"
            print_success "edgeag started in background (PID: $pid)"
            print_info "PID file: $BIN_DIR/edgeag.pid"
            ;;
        *)
            print_error "Unknown run target: '$target'"
            echo "Supported targets: http, tui, daemon"
            exit 1
            ;;
    esac
}

# ── 调试（构建 + 运行）─────────────────────────────────────────────────────────

debug() {
    local target="${1:-http}"
    build "$target"
    run "$target"
}

# ── 停止 ──────────────────────────────────────────────────────────────────────

stop() {
    local target="${1:-http}"

    case "$target" in
        http|server|be|daemon)
            if [ -f "$BIN_DIR/edgeag.pid" ]; then
                local pid
                pid=$(cat "$BIN_DIR/edgeag.pid")
                if kill -0 "$pid" 2>/dev/null; then
                    print_info "Stopping edgeag (PID: $pid)..."
                    kill -TERM "$pid" 2>/dev/null || true
                    sleep 2
                    if kill -0 "$pid" 2>/dev/null; then
                        print_warn "Process still alive, forcing kill..."
                        kill -9 "$pid" 2>/dev/null || true
                    fi
                    print_success "edgeag stopped"
                else
                    print_warn "Process $pid not running"
                fi
                rm -f "$BIN_DIR/edgeag.pid"
            else
                print_info "No PID file found, trying to kill by port..."
                kill_port "$DEFAULT_HTTP_PORT"
            fi
            ;;
        all)
            stop http
            ;;
        *)
            print_error "Unknown stop target: '$target'"
            echo "Supported targets: http, all"
            exit 1
            ;;
    esac
}

# ── 状态 ──────────────────────────────────────────────────────────────────────

status() {
    echo ""
    echo -e "${BLUE}╔══════════════════════════════════════════════════════╗${NC}"
    echo -e "${BLUE}║${NC}              ${GREEN}edgeag Status${NC}                         ${BLUE}║${NC}"
    echo -e "${BLUE}╚══════════════════════════════════════════════════════╝${NC}"
    echo ""

    # Check HTTP server
    if [ -f "$BIN_DIR/edgeag.pid" ]; then
        local pid
        pid=$(cat "$BIN_DIR/edgeag.pid")
        if kill -0 "$pid" 2>/dev/null; then
            echo -e "  ${GREEN}●${NC} HTTP Server:  ${GREEN}Running${NC} (PID: $pid, Port: $DEFAULT_HTTP_PORT)"
        else
            echo -e "  ${RED}●${NC} HTTP Server:  ${RED}Stopped${NC} (stale PID file)"
        fi
    else
        echo -e "  ${YELLOW}●${NC} HTTP Server:  ${YELLOW}Not started${NC}"
    fi

    # Check port
    if command -v lsof >/dev/null 2>&1; then
        local port_pids
        port_pids=$(lsof -ti ":$DEFAULT_HTTP_PORT" 2>/dev/null || true)
        if [ -n "$port_pids" ]; then
            echo -e "  ${GREEN}●${NC} Port $DEFAULT_HTTP_PORT: ${GREEN}In use${NC} (PIDs: $port_pids)"
        else
            echo -e "  ${YELLOW}●${NC} Port $DEFAULT_HTTP_PORT: ${YELLOW}Available${NC}"
        fi
    fi

    # Check centag connection
    echo ""
    if command -v curl >/dev/null 2>&1; then
        if curl -s --connect-timeout 2 "$DEFAULT_CENTAG_URL/healthz" >/dev/null 2>&1; then
            echo -e "  ${GREEN}●${NC} centag:       ${GREEN}Connected${NC} ($DEFAULT_CENTAG_URL)"
        else
            echo -e "  ${YELLOW}●${NC} centag:       ${YELLOW}Disconnected${NC} ($DEFAULT_CENTAG_URL)"
        fi
    fi

    echo ""
    echo -e "  ${CYAN}Binary:${NC} $HTTP_BIN"
    echo -e "  ${CYAN}Version:${NC} $EDGEAG_VERSION"
    echo ""
}

# ── 日志 ──────────────────────────────────────────────────────────────────────

logs() {
    if [ -f "$BIN_DIR/edgeag.pid" ]; then
        local pid
        pid=$(cat "$BIN_DIR/edgeag.pid")
        if kill -0 "$pid" 2>/dev/null; then
            print_info "Showing logs for edgeag (PID: $pid)..."
            print_info "Press Ctrl+C to exit"
            tail -f /dev/null  # Placeholder - in real implementation, log to file
        else
            print_warn "Process $pid not running"
        fi
    else
        print_warn "No edgeag process found"
    fi
}

# ── 测试 ──────────────────────────────────────────────────────────────────────

test() {
    check_go
    print_info "Running tests..."
    if go test ./... -v -count=1; then
        print_success "All tests passed"
    else
        print_error "Some tests failed"
        exit 1
    fi
}

# ── 清理 ──────────────────────────────────────────────────────────────────────

clean() {
    print_info "Cleaning build artifacts..."
    rm -rf "$BIN_DIR"
    rm -rf "$PROJECT_ROOT/tmp"
    print_success "Clean completed"
}

# ── 帮助 ──────────────────────────────────────────────────────────────────────

show_version() {
    echo ""
    echo -e "${BLUE}╔══════════════════════════════════════════════════════╗${NC}"
    echo -e "${BLUE}║${NC}              ${GREEN}edgeag${NC}                                ${BLUE}║${NC}"
    echo -e "${BLUE}║${NC}  ${CYAN}Edge agent client for centag${NC}                    ${BLUE}║${NC}"
    echo -e "${BLUE}║${NC}  ${CYAN}Version: ${EDGEAG_VERSION}$(printf '%*s' $((38-${#EDGEAG_VERSION})) '')${BLUE}║${NC}"
    echo -e "${BLUE}╚══════════════════════════════════════════════════════╝${NC}"
    echo ""
}

show_short_help() {
    echo ""
    echo -e "${BLUE}╔══════════════════════════════════════════════════════╗${NC}"
    echo -e "${BLUE}║${NC}              ${GREEN}edgeag Manager${NC}                        ${BLUE}║${NC}"
    echo -e "${BLUE}║${NC}  ${CYAN}版本: ${EDGEAG_VERSION}$(printf '%*s' $((31-${#EDGEAG_VERSION})) '')${BLUE}║${NC}"
    echo -e "${BLUE}╚══════════════════════════════════════════════════════╝${NC}"
    echo ""
    echo -e "${GREEN}用法: ./start.sh <命令> [参数...]${NC}"
    echo ""
    echo -e "${YELLOW}命令列表:${NC}"
    echo ""

    # ── 快速开始 ──
    echo -e "  ${CYAN}── 快速开始 ──────────────────────────────────────────${NC}"
    echo -e "  ${GREEN}build${NC}    <all|http|tui>           构建项目"
    echo -e "  ${GREEN}webui${NC}                            构建前端 WebUI"
    echo -e "  ${GREEN}run${NC}      <http|tui|daemon>        运行服务"
    echo -e "  ${GREEN}debug${NC}    <http|tui>                构建并运行（调试用）"
    echo -e "  ${GREEN}test${NC}                             运行测试"
    echo ""

    # ── 服务管理 ──
    echo -e "  ${CYAN}── 服务管理 ──────────────────────────────────────────${NC}"
    echo -e "  ${GREEN}stop${NC}     <http|all>               停止服务"
    echo -e "  ${GREEN}status${NC}                           查看服务状态"
    echo -e "  ${GREEN}logs${NC}                             查看服务日志"
    echo ""

    # ── 其他 ──
    echo -e "  ${CYAN}── 其他 ──────────────────────────────────────────────${NC}"
    echo -e "  ${GREEN}clean${NC}                            清理构建产物"
    echo -e "  ${GREEN}version${NC}                          显示版本信息"
    echo -e "  ${GREEN}help${NC}                             显示此帮助信息"
    echo ""

    echo -e "  ${YELLOW}提示:${NC} 运行 ${GREEN}./start.sh <命令> --help${NC} 查看命令的详细用法"
    echo -e "        运行 ${GREEN}./start.sh --version${NC} 查看版本信息"
    echo ""
}

show_command_help() {
    local cmd="$1"
    echo ""
    case "$cmd" in
        build)
            echo -e "${GREEN}构建命令${NC}"
            echo ""
            echo "用法: ./start.sh build [target]"
            echo ""
            echo "构建目标:"
            echo "  all    - 构建所有组件（默认）"
            echo "  http   - 构建HTTP服务器"
            echo "  tui    - 构建TUI客户端"
            echo ""
            echo "示例:"
            echo "  ./start.sh build          # 构建所有"
            echo "  ./start.sh build http     # 仅构建HTTP服务器"
            echo "  ./start.sh build tui      # 仅构建TUI客户端"
            ;;
        webui)
            echo -e "${GREEN}构建前端 WebUI${NC}"
            echo ""
            echo "用法: ./start.sh webui"
            echo ""
            echo "构建 web/ 目录下的 Vue 前端项目，输出到 web/static/"
            echo ""
            echo "示例:"
            echo "  ./start.sh webui          # 构建前端"
            ;;
        debug)
            echo -e "${GREEN}调试命令（构建 + 运行）${NC}"
            echo ""
            echo "用法: ./start.sh debug [target]"
            echo ""
            echo "目标:"
            echo "  http   - 构建并运行HTTP服务器（默认）"
            echo "  tui    - 构建并运行TUI客户端"
            echo ""
            echo "示例:"
            echo "  ./start.sh debug          # 构建并运行HTTP服务器"
            echo "  ./start.sh debug tui      # 构建并运行TUI客户端"
            ;;
        run)
            echo -e "${GREEN}运行命令${NC}"
            echo ""
            echo "用法: ./start.sh run <target> [options]"
            echo ""
            echo "运行目标:"
            echo "  http     - 运行HTTP服务器（默认）"
            echo "  tui      - 运行TUI客户端"
            echo "  daemon   - 后台运行HTTP服务器"
            echo ""
            echo "选项:"
            echo "  --port <port>        - 监听端口（默认: 20070）"
            echo "  --centag-url <url>   - centag服务地址（默认: http://127.0.0.1:20060）"
            echo ""
            echo "示例:"
            echo "  ./start.sh run http                    # 运行HTTP服务器"
            echo "  ./start.sh run http --port 8080        # 指定端口"
            echo "  ./start.sh run tui                     # 运行TUI客户端"
            echo "  ./start.sh run daemon                  # 后台运行"
            ;;
        stop)
            echo -e "${GREEN}停止命令${NC}"
            echo ""
            echo "用法: ./start.sh stop [target]"
            echo ""
            echo "停止目标:"
            echo "  http  - 停止HTTP服务器（默认）"
            echo "  all   - 停止所有服务"
            echo ""
            echo "示例:"
            echo "  ./start.sh stop         # 停止HTTP服务器"
            echo "  ./start.sh stop all     # 停止所有服务"
            ;;
        *)
            echo -e "${YELLOW}未知命令: '$cmd'${NC}"
            echo ""
            show_short_help
            ;;
    esac
}

# ── 主入口 ────────────────────────────────────────────────────────────────────

main() {
    # --version / version 显示版本信息
    if [ "${1:-}" = "--version" ] || [ "${1:-}" = "version" ]; then
        show_version
        exit 0
    fi

    # 无参数 / --help / -h / help 显示命令列表
    if [ -z "${1:-}" ] || [ "${1:-}" = "--help" ] || [ "${1:-}" = "-h" ] || [ "${1:-}" = "help" ]; then
        show_short_help
        exit 0
    fi

    local cmd="${1:-}"
    shift || true

    # 如果参数中包含 --help/-h，显示该命令的详细帮助
    for arg in "$@"; do
        if [ "$arg" = "--help" ] || [ "$arg" = "-h" ]; then
            show_command_help "$cmd"
            exit 0
        fi
    done

    case "$cmd" in
        # ── 构建 ─────────────────────────────────────────────────────
        build)
            build "${1:-all}"
            ;;

        # ── 构建前端 ─────────────────────────────────────────────────
        webui)
            webui
            ;;

        # ── 运行 ─────────────────────────────────────────────────────
        run)
            local target="${1:-http}"
            shift || true
            local port="$DEFAULT_HTTP_PORT"
            local centag_url="$DEFAULT_CENTAG_URL"
            
            # 解析参数
            while [ $# -gt 0 ]; do
                case "$1" in
                    --port)
                        port="${2:-$DEFAULT_HTTP_PORT}"
                        shift 2
                        ;;
                    --centag-url)
                        centag_url="${2:-$DEFAULT_CENTAG_URL}"
                        shift 2
                        ;;
                    *)
                        shift
                        ;;
                esac
            done
            
            run "$target" "$port" "$centag_url"
            ;;

        # ── 调试（构建 + 运行）──────────────────────────────────────
        debug)
            debug "${1:-http}"
            ;;

        # ── 停止 ─────────────────────────────────────────────────────
        stop)
            stop "${1:-http}"
            ;;

        # ── 状态 ─────────────────────────────────────────────────────
        status)
            status
            ;;

        # ── 日志 ─────────────────────────────────────────────────────
        logs)
            logs
            ;;

        # ── 测试 ─────────────────────────────────────────────────────
        test)
            test
            ;;

        # ── 清理 ─────────────────────────────────────────────────────
        clean)
            clean
            ;;

        # ── 版本 ─────────────────────────────────────────────────────
        version|--version|-v)
            show_version
            ;;

        # ── 帮助 ─────────────────────────────────────────────────────
        help|--help|-h)
            show_short_help
            ;;

        *)
            print_error "未知命令: $cmd"
            echo ""
            show_short_help
            exit 1
            ;;
    esac
}

# 执行主入口
main "$@"
