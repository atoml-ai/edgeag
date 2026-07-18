# edgeag 执行路径：本机工具 vs centag Pi 沙箱

edgeag 是 centag 的**瘦 Agent 客户端**。工具默认在**本机 workspace**执行；需要强隔离时，应切换到 centag 的 **Pi（`#pi` / `pi-agent`）** 路径，而不是在 edgeag 内嵌 Docker。

## 对比

| 维度 | 本机工具（edgeag 默认） | Pi 沙箱（centag `#pi`） |
|------|-------------------------|-------------------------|
| Loop 位置 | edgeag | 服务端 / Pi sandbox |
| 工具执行位置 | 用户机器上的 workspace | Docker 容器 |
| 适用 | 个人开发、读写本地工程 | 不可信代码、团队隔离、审计 |
| 权限模型 | edgeag 确认弹窗 + 路径沙箱 | Pi 安全策略 + 容器边界 |
| 如何启用 | `proxy_mode: transparent`（或默认） | `X-Proxy-Mode: pi-agent` / `#pi` |
| edgeag 改动 | 无（本地工具注册表） | 仅切换策略头，不实现 Docker 执行器 |

## 推荐用法

```text
日常编码 ──► edgeag 本机工具 + transparent
不可信/隔离 ──► centag #pi（edgeag 只换 mode，或直连 centag）
```

创建会话示例（本机）：

```bash
curl -s -X POST http://127.0.0.1:20070/api/v1/pc-agent/sessions \
  -H 'Content-Type: application/json' \
  -d '{"workspace":"/path/to/project","proxy_mode":"transparent"}'
```

切换 Pi（由 centag 执行沙箱 Agent；edgeag 作为薄客户端透传 mode 即可）：

```bash
curl -s -X POST http://127.0.0.1:20070/api/v1/pc-agent/sessions \
  -H 'Content-Type: application/json' \
  -d '{"workspace":"/path/to/project","proxy_mode":"pi-agent"}'
```

> 注意：Pi 模式要求 centag 侧 Pi Sandbox / 业务插件就绪；不可用时应看到 bypass/degraded 或明确错误，而不是静默落到本机写盘。

## 与并行只读工具

本机路径下，当 `tools.execution_mode: parallel` 时，**同一轮全部为只读工具**（list_dir / read_file / glob / grep）会并行执行；一旦批内含 write/bash/edit，整批退回顺序执行。
