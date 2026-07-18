# edgeag 配置说明

## 配置文件

默认路径：`~/.edgeag/config.yaml`（若不存在则兼容 `~/.ai-assistant/config.yaml`）。

优先级：**环境变量 > YAML > 默认值**。

## 配置项

### centag

上游 LLM 网关（centag）连接与策略。YAML 键 `centag` 为首选，旧键 `proxyclaw` 仍可读取。

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `url` | string | `http://127.0.0.1:20060` | centag 服务地址 |
| `api_key` | string | — | API Key（可选） |
| `timeout` | duration | `5m` | 单次 LLM HTTP 超时（多轮工具场景建议 ≥2m；配置低于 2m 时会自动抬升到 5m） |
| `proxy_mode` | string | `transparent` | 默认 `X-Proxy-Mode`（瘦客户端推荐 transparent） |
| `pipeline_id` | string | — | 可选 `X-Pipeline-ID` 强绑定 |

> `transparent`：不替换客户端 system，适合 edgeag 本地 workspace 上下文。  
> 需要服务端人设时再切 `#d` / 指定 pipeline（注意可能替换 system）。

### agent

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `default_model` | string | `default` | 默认模型名；透明模式下勿用 `pipeline.direct-backend`（会覆盖为直连模板） |
| `max_turns` | int | `30` | Agent Loop 最大轮次 |
| `timeout` | duration | `600s` | 单次 Prompt 超时 |
| `max_tokens` | int | `0` | LLM 响应 max tokens，0 表示上游默认 |

### tools

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `execution_mode` | string | `parallel` | `sequential` / `parallel`（parallel 仅对「整批只读工具」生效；含写工具时自动顺序） |
| `max_parallel` | int | `5` | 并行上限 |
| `timeout` | duration | `60s` | 单个工具（如 bash）超时 |

执行路径说明见 [execution-modes.md](./execution-modes.md)（本机工具 vs Pi 沙箱）。

### reliability

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `llm_max_retries` | int | `2` | 可重试错误最大重试次数 |
| `llm_retry_backoff` | duration | `500ms` | 初始退避（指数增长） |

### compaction / extensions

见历史说明；行为未变。

## 默认配置示例

```yaml
centag:
  url: http://127.0.0.1:20060
  timeout: 5m
  proxy_mode: transparent

agent:
  default_model: pipeline.direct-backend
  max_turns: 30
  timeout: 600s

tools:
  execution_mode: sequential
  max_parallel: 5
  timeout: 60s

reliability:
  llm_max_retries: 2
  llm_retry_backoff: 500ms

compaction:
  enabled: true
  max_tokens: 128000
  threshold: 0.8
  preserve_recent: 10

extensions:
  enabled: true
  paths:
    - ~/.edgeag/extensions/
    - .edgeag/extensions/
```

## 环境变量

| 环境变量 | 对应配置项 |
|----------|-----------|
| `CENTAG_URL` / `PROXYCLAW_URL` | `centag.url` |
| `CENTAG_API_KEY` / `PROXYCLAW_API_KEY` | `centag.api_key` |
| `CENTAG_PROXY_MODE` | `centag.proxy_mode` |
| `CENTAG_PIPELINE_ID` | `centag.pipeline_id` |
| `CENTAG_TIMEOUT` / `EDGEAG_CENTAG_TIMEOUT` | `centag.timeout`（秒） |
| `EDGEAG_MODEL` / `AI_ASSISTANT_MODEL` | `agent.default_model` |
| `EDGEAG_MAX_TURNS` | `agent.max_turns` |
| `EDGEAG_AGENT_TIMEOUT` | `agent.timeout`（秒） |
| `EDGEAG_TOOL_TIMEOUT` | `tools.timeout`（秒） |
| `EDGEAG_LLM_MAX_RETRIES` | `reliability.llm_max_retries` |
| `EDGEAG_LLM_RETRY_BACKOFF_MS` | `reliability.llm_retry_backoff`（毫秒） |
| `EDGEAG_PORT` / `AI_ASSISTANT_PORT` | 监听端口 |
| `EDGEAG_MODE` / `AI_ASSISTANT_MODE` | gin 模式 |

## 健康检查

`GET /healthz` 返回：

```json
{
  "status": "ok",
  "centag": {
    "url": "http://127.0.0.1:20060",
    "proxy_mode": "transparent",
    "reachable": true
  }
}
```

centag 不可达时 `status` 为 `degraded`，`reachable` 为 `false`（HTTP 仍为 200，便于探活本机进程）。
