# AI Assistant 配置说明

## 配置文件

配置文件默认为 `~/.ai-assistant/config.yaml`，首次启动时自动创建并写入默认值。

## 配置项

### proxyclaw

ProxyClaw 后端连接配置。

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `url` | string | `http://127.0.0.1:20060` | ProxyClaw 服务地址 |
| `api_key` | string | — | API Key（可选，用于认证） |
| `timeout` | duration | `30s` | 单次 LLM 请求超时 |

### agent

Agent 行为配置。

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `default_model` | string | `gpt-4` | 默认模型名称 |
| `max_turns` | int | `30` | Agent Loop 最大轮次，防止死循环 |
| `timeout` | duration | `600s` | 单次 Prompt 超时 |

### tools

工具执行配置。

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `execution_mode` | string | `sequential` | 工具执行模式：`sequential`（顺序）/ `parallel`（并行） |
| `max_parallel` | int | `5` | 并行执行时最大并发数 |
| `timeout` | duration | `30s` | 单个工具执行超时 |

### compaction

上下文压缩配置。当 Token 估算超过阈值时自动压缩旧消息。

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `enabled` | bool | `true` | 是否启用压缩 |
| `max_tokens` | int | `128000` | 最大 Token 数 |
| `threshold` | float | `0.8` | 压缩触发阈值（Token 使用率） |
| `preserve_recent` | int | `10` | 保留最近 N 条消息不被压缩 |

### extensions

扩展系统配置。

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `enabled` | bool | `true` | 是否启用扩展 |
| `paths` | []string | `["~/.ai-assistant/extensions/", ".ai-assistant/extensions/"]` | 扩展搜索路径 |

## 默认配置示例

```yaml
proxyclaw:
  url: http://127.0.0.1:20060
  timeout: 30s

agent:
  default_model: gpt-4
  max_turns: 30
  timeout: 600s

tools:
  execution_mode: sequential
  max_parallel: 5
  timeout: 30s

compaction:
  enabled: true
  max_tokens: 128000
  threshold: 0.8
  preserve_recent: 10

extensions:
  enabled: true
  paths:
    - ~/.ai-assistant/extensions/
    - .ai-assistant/extensions/
```

## 环境变量

部分配置可通过环境变量覆盖：

| 环境变量 | 对应配置项 |
|----------|-----------|
| `PROXYCLAW_URL` | `proxyclaw.url` |
| `PROXYCLAW_API_KEY` | `proxyclaw.api_key` |
| `AI_ASSISTANT_MODEL` | `agent.default_model` |
