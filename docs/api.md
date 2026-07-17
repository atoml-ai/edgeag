# AI Assistant API 文档

## 基础信息

- **Base URL**: `http://127.0.0.1:20070/api/v1/pc-agent`
- **协议**: HTTP/JSON + SSE

---

## 会话管理

### 创建会话

```
POST /sessions
```

创建新的 Agent 会话。每个会话维护独立的对话历史和 Agent 状态。

**请求体**:

```json
{
  "workspace": "/path/to/project",
  "model": "gpt-4",
  "max_turns": 30
}
```

| 字段 | 类型 | 必填 | 默认值 | 说明 |
|------|------|:---:|--------|------|
| `workspace` | string | 否 | `.` | 工作目录路径 |
| `model` | string | 否 | `gpt-4` | 模型名称 |
| `max_turns` | int | 否 | `30` | Agent Loop 最大轮次 |

**响应**:

```json
{
  "id": "pc_1234567890",
  "workspace": "/path/to/project",
  "model": "gpt-4",
  "created_at": "2026-07-04T00:00:00Z"
}
```

### 列出会话

```
GET /sessions
```

**响应**:

```json
{
  "sessions": [
    {
      "id": "pc_1234567890",
      "workspace": "/path/to/project",
      "model": "gpt-4",
      "created_at": "2026-07-04T00:00:00Z"
    }
  ]
}
```

### 获取会话消息历史

```
GET /sessions/:id/messages
```

**响应**:

```json
{
  "messages": [
    {
      "id": 1,
      "role": "user",
      "content": "请帮我分析这个项目的结构",
      "timestamp": "2026-07-04T00:00:00Z"
    }
  ]
}
```

> 需要注入 `SessionStore` 以启用持久化。

### 删除会话

```
DELETE /sessions/:id
```

**响应**:

```json
{ "message": "session deleted" }
```

---

## 提示与对话

### 发送提示

```
POST /prompt
```

向已存在的会话发送用户消息，Agent 开始多轮推理。

**请求体**:

```json
{
  "session_id": "pc_1234567890",
  "content": "请帮我分析这个项目的结构"
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|:---:|------|
| `session_id` | string | 是 | 会话 ID |
| `content` | string | 是 | 用户消息内容 |

**响应**:

```json
{
  "message": "prompt accepted",
  "session_id": "pc_1234567890"
}
```

> 提示请求立即返回，Agent Loop 异步执行。需要连接 SSE 事件流获取实时进度。

### SSE 事件流

```
GET /events/:id
```

通过 Server-Sent Events 接收 Agent Loop 的实时事件。

**请求头**: `Accept: text/event-stream`

**事件类型**:

| 事件 | 说明 | 附带字段 |
|------|------|---------|
| `connected` | 连接成功 | — |
| `agent_start` | Agent Loop 开始 | — |
| `agent_end` | Agent Loop 结束 | — |
| `message_start` | 消息开始 | — |
| `message_update` | 消息增量内容 | `content` |
| `message_end` | 消息结束 | — |
| `tool_start` | 工具开始执行 | `tool_name`, `tool_input` |
| `tool_end` | 工具执行完成 | `tool_result` |
| `tool_permission_request` | 需要用户确认权限 | `tool_name`, `tool_input`, `confirm_id` |
| `tool_denied` | 工具被拒绝 | `tool_name`, `error` |
| `error` | 错误 | `error` |

**示例**:

```
data: {"type":"connected"}

data: {"type":"agent_start"}

data: {"type":"tool_permission_request","tool_name":"bash","tool_input":"ls -la","confirm_id":"perm_001"}

data: {"type":"tool_start","tool_name":"bash","tool_input":"ls -la"}

data: {"type":"tool_end","tool_result":"total 42\ndrwxr-xr-x ..."}

data: {"type":"message_update","content":"根据分析，项目结构包含..."}

data: {"type":"message_end"}

data: {"type":"agent_end"}
```

---

## 权限确认

### 确认工具权限

```
POST /sessions/:id/confirm?confirm_id=perm_001
```

**请求体**:

```json
{
  "approved": true,
  "reason": "",
  "trust_tool": false
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|:---:|------|
| `approved` | bool | 是 | 是否批准 |
| `trust_tool` | bool | 否 | 本次会话内信任该工具，后续同类自动通过 |

---

## 配置管理

### 获取配置

```
GET /config
```

### 更新配置

```
PUT /config
```

```json
{
  "proxyclaw": { "url": "http://127.0.0.1:20060" },
  "agent": { "default_model": "gpt-4", "max_turns": 30 }
}
```

### 重置配置

```
POST /config/reset
```

恢复为默认配置。

---

## 工作目录

### 列出工作目录

```
GET /workspaces
```

### 创建工作目录

```
POST /workspaces
```

```json
{
  "name": "My Project",
  "path": "/path/to/project"
}
```

### 获取工作目录

```
GET /workspaces/:id
```

### 更新工作目录

```
PUT /workspaces/:id
```

```json
{
  "name": "Updated Name"
}
```

### 删除工作目录

```
DELETE /workspaces/:id
```

### 获取工作目录文件列表

```
GET /workspaces/:id/files
```

---

## 错误响应

所有错误响应格式:

```json
{
  "error": "错误描述"
}
```

| HTTP 状态码 | 说明 |
|------------|------|
| 200 | 成功 |
| 400 | 请求参数错误 |
| 404 | 资源不存在 |
| 500 | 服务器内部错误 |
