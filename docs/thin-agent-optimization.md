# edgeag 瘦 Agent 改造说明

## 定位

edgeag 是 centag 的**瘦 Agent 执行客户端**：

- **拥有**：Agent Loop、本地工具、权限确认、会话/UI
- **不拥有**：模型路由、流水线策略、审核/缓存/计费（由 centag 集中管理）
- **通信**：仅通过 `POST /v1/chat/completions` + 策略头

## 评测后改造（已实现）

| ID | 改动 |
|----|------|
| P0-1 | LLM HTTP 超时低于 2m 自动抬升到 5m |
| P0-2 | 默认模型 `default`；透明模式下纠正 `pipeline.direct-backend` |
| P1-1 | 收紧 text→bash：拒绝箭头/架构图误触发 |
| P1-2 | 超时/中断错误带 `can_resume`，同 session 可再 prompt |
| P2-1 | SSE 增加 `turn` / `turn_start` / `turn_end` |
| P1-3 | 启动日志打印 config_path 与关键超时/mode/model |
| P2-3 | e2e 禁止默认硬编码厂商模型 |
| P3-1 | 只读工具批可并行（`tools.execution_mode=parallel`） |
| P3-2 | 文档：本机工具 vs `#pi`（`docs/execution-modes.md`） |
| P3-3 | workspace 效率提示 + 空响应用提示续轮而非直接结束 |

## 分阶段落地（已实现）

### Phase 1 — 策略可控

- 请求透传：`X-Proxy-Mode` / `X-Pipeline-ID` / `X-Session-ID`
- 默认模式：`transparent`（适合本地 Loop + workspace system）
- 创建会话可覆盖：`proxy_mode` / `pipeline_id`
- SSE 事件：`proxy_meta`（含 `degraded` / `bypass`）

### Phase 2 — 配置与超时

- 优先级：环境变量 > YAML > 默认值
- YAML 首选键：`centag:`（兼容 `proxyclaw:`）
- Agent / LLM HTTP / Tool（bash）超时从配置贯通

### Phase 3 — 可靠性

- LLM 调用：可重试错误有限退避（连接失败 / 5xx / 超时）
- `/healthz`：区分本机 `ok` 与 centag `reachable`

### Phase 4 — 可观测错误

- 稳定错误码：`UPSTREAM_*` / `AGENT_CANCELLED` 等
- SSE `error` 事件携带 `error_code` / `retryable`

## 关键环境变量

| 变量 | 说明 |
|------|------|
| `CENTAG_URL` | 上游地址 |
| `CENTAG_PROXY_MODE` | 默认代理模式 |
| `CENTAG_PIPELINE_ID` | 可选流水线 ID |
| `EDGEAG_PORT` | 监听端口 |
| `EDGEAG_AGENT_TIMEOUT` | Prompt 超时（秒） |
| `EDGEAG_TOOL_TIMEOUT` | 工具超时（秒） |
| `EDGEAG_LLM_MAX_RETRIES` | LLM 重试次数 |

## 与 Pi 路径

- **本机工具（edgeag）**：个人/桌面编码默认路径
- **Pi 沙箱（centag `#pi`）**：需要容器隔离时切换模式，不在 edgeag 内嵌 Docker
