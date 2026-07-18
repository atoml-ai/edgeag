#!/usr/bin/env python3
"""edgeag end-to-end agent evaluation with auto permission confirm."""

from __future__ import annotations

import json
import os
import sys
import threading
import time
import urllib.error
import urllib.request
from collections import Counter
from dataclasses import dataclass, field
from typing import Any, Optional

BASE = os.environ.get("EDGEAG_URL", "http://127.0.0.1:20070")
WORKSPACE = os.environ.get("EDGEAG_WORKSPACE", "/tmp/edgeag-e2e-ws")
# 默认不指定模型：交给 edgeag / centag 默认解析。禁止在脚本内硬编码厂商模型名。
MODEL = os.environ.get("EDGEAG_MODEL", "").strip()
PROXY_MODE = os.environ.get("CENTAG_PROXY_MODE", "transparent")
MAX_TURNS = int(os.environ.get("EDGEAG_MAX_TURNS", "30"))
TASK_TIMEOUT = int(os.environ.get("EDGEAG_TASK_TIMEOUT", "420"))

if MODEL and ("qwen" in MODEL.lower() or "gpt-" in MODEL.lower() or "/" in MODEL):
    print(
        "WARN: EDGEAG_MODEL looks like a vendor model id; prefer omitting it "
        "so centag default backend/pipeline is used:",
        MODEL,
        flush=True,
    )


def http_json(method: str, path: str, body: Optional[dict] = None) -> Any:
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(
        BASE + path,
        data=data,
        method=method,
        headers={"Content-Type": "application/json", "Accept": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=60) as resp:
        raw = resp.read().decode()
        return json.loads(raw) if raw else None


@dataclass
class TaskResult:
    name: str
    prompt: str
    ok: bool = False
    error: str = ""
    duration_s: float = 0.0
    events: Counter = field(default_factory=Counter)
    tools: list[str] = field(default_factory=list)
    tool_errors: list[str] = field(default_factory=list)
    messages: list[str] = field(default_factory=list)
    proxy_meta: list[dict] = field(default_factory=list)
    error_codes: list[str] = field(default_factory=list)
    files_touched: list[str] = field(default_factory=list)


class SessionRunner:
    def __init__(self, session_id: str):
        self.session_id = session_id
        self._lock = threading.Lock()
        self._events: list[dict] = []
        self._done = threading.Event()
        self._agent_ended = threading.Event()
        self._stop = threading.Event()
        self._thread = threading.Thread(target=self._sse_loop, daemon=True)
        self._thread.start()
        time.sleep(0.3)

    def _sse_loop(self) -> None:
        url = f"{BASE}/api/v1/pc-agent/events/{self.session_id}"
        req = urllib.request.Request(url, headers={"Accept": "text/event-stream"})
        try:
            with urllib.request.urlopen(req, timeout=TASK_TIMEOUT + 60) as resp:
                while not self._stop.is_set():
                    line = resp.readline()
                    if not line:
                        break
                    text = line.decode("utf-8", errors="replace").rstrip("\r\n")
                    if text.startswith("data:"):
                        payload = text[5:].lstrip()
                        if payload:
                            self._handle_data(payload)
        except Exception as e:
            with self._lock:
                self._events.append({"type": "sse_error", "error": str(e)})
            self._agent_ended.set()

    def _handle_data(self, payload: str) -> None:
        try:
            evt = json.loads(payload)
        except json.JSONDecodeError:
            return
        with self._lock:
            self._events.append(evt)
        et = evt.get("type")
        if et == "tool_permission_request":
            cid = evt.get("confirm_id")
            if cid:
                try:
                    http_json(
                        "POST",
                        f"/api/v1/pc-agent/sessions/{self.session_id}/confirm?confirm_id={cid}",
                        {"approved": True, "trust_tool": True, "reason": "e2e auto-approve"},
                    )
                    print(f"  [auto-confirm] {evt.get('tool_name')} id={cid}", flush=True)
                except Exception as e:
                    with self._lock:
                        self._events.append({"type": "confirm_error", "error": str(e)})
        if et == "tool_start":
            print(f"  [tool] {evt.get('tool_name')}", flush=True)
        if et == "error":
            print(f"  [error] {evt.get('error_code')}: {str(evt.get('error'))[:160]}", flush=True)
        if et == "proxy_meta":
            print(f"  [proxy_meta] mode={evt.get('proxy_mode')} degraded={evt.get('degraded')}", flush=True)
        if et == "agent_end":
            self._agent_ended.set()

    def run_prompt(self, prompt: str) -> list[dict]:
        with self._lock:
            self._events.clear()
        self._agent_ended.clear()
        http_json(
            "POST",
            "/api/v1/pc-agent/prompt",
            {"session_id": self.session_id, "content": prompt},
        )
        if not self._agent_ended.wait(timeout=TASK_TIMEOUT):
            raise TimeoutError(f"task timed out after {TASK_TIMEOUT}s")
        time.sleep(0.5)
        with self._lock:
            return list(self._events)

    def close(self) -> None:
        self._stop.set()
        try:
            http_json("DELETE", f"/api/v1/pc-agent/sessions/{self.session_id}")
        except Exception:
            pass


def summarize(name: str, prompt: str, events: list[dict], t0: float) -> TaskResult:
    tr = TaskResult(name=name, prompt=prompt, duration_s=time.time() - t0)
    content_parts: list[str] = []
    for e in events:
        et = e.get("type") or "unknown"
        tr.events[et] += 1
        if et == "tool_start" and e.get("tool_name"):
            tr.tools.append(e["tool_name"])
        if et == "tool_end":
            if e.get("is_error"):
                tr.tool_errors.append(f"{e.get('tool_name')}: {str(e.get('tool_result', ''))[:200]}")
            # heuristic: write/edit paths
            tip = e.get("tool_input") or ""
            if "path" in tip or "file" in tip:
                tr.files_touched.append(tip[:180])
        if et == "message_update" and e.get("content"):
            content_parts.append(e["content"])
        if et == "proxy_meta":
            tr.proxy_meta.append(
                {
                    "proxy_mode": e.get("proxy_mode"),
                    "pipeline_id": e.get("pipeline_id"),
                    "degraded": e.get("degraded"),
                    "bypass": e.get("bypass"),
                }
            )
        if et == "error":
            tr.error = e.get("error") or "unknown error"
            if e.get("error_code"):
                tr.error_codes.append(e["error_code"])
        if et == "sse_error":
            tr.error = e.get("error") or "sse error"
    if content_parts:
        tr.messages.append("".join(content_parts))
    # success heuristic: finished without hard error, or produced content / tools
    hard_fail = bool(tr.error) and "达到最大轮次" not in tr.error
    tr.ok = (not hard_fail) and (tr.events.get("agent_end", 0) > 0) and (
        bool(tr.messages) or bool(tr.tools)
    )
    if hard_fail and not tr.ok:
        pass
    elif tr.events.get("agent_end", 0) == 0 and not tr.error:
        tr.error = "missing agent_end"
        tr.ok = False
    return tr


TASKS = [
    {
        "name": "T1_codebase_recon",
        "prompt": """你是本地编码助手。请在当前 workspace 内完成一次代码勘察（必须真实调用工具，不要空想）：
1) 用 list_dir / glob / grep / read_file 了解项目结构
2) 找出 Agent Loop 入口与 centag 调用位置
3) 输出一份简洁架构报告，包含：目录职责、主调用链、配置优先级、当前默认 proxy_mode
请用中文，结构化输出。""",
    },
    {
        "name": "T2_implement_ratelimit",
        "prompt": """请在当前 workspace 实现一个可运行的小型模块（真实写文件，不要只给方案）：
目标：实现 `ratelimit/` 包
要求：
1) `ratelimit/limiter.go`：Token Bucket，方法 Allow() bool，支持构造 New(rate float64, burst int)
2) `ratelimit/limiter_test.go`：至少 2 个单元测试（突发耗尽、补充后恢复）
3) 写完后用 bash 执行：`go test ./ratelimit/ -count=1`，根据输出修复直到通过
完成后简要说明设计与测试结果。""",
    },
    {
        "name": "T3_ops_health_design",
        "prompt": """请完成「运维可观测」落地任务（需要读现有代码并可能改文件）：
1) 阅读 internal/handler 中 Healthz 与配置相关代码
2) 在 workspace 根目录新增 `docs/runbook-edgeag.md`，写一份运维手册，包含：
   - 如何判断 centag 不可达 vs edgeag 自身故障
   - 关键环境变量与推荐默认
   - 一次完整排障流程（healthz → sessions → SSE error_code）
3) 手册必须引用真实字段名（如 centag.reachable、error_code、proxy_mode）
完成后给出手册路径与要点摘要。""",
    },
]


def prepare_workspace() -> None:
    os.makedirs(WORKSPACE, exist_ok=True)
    # seed minimal go module so coding task can test
    mod = os.path.join(WORKSPACE, "go.mod")
    if not os.path.exists(mod):
        with open(mod, "w", encoding="utf-8") as f:
            f.write("module edgeag-e2e\n\ngo 1.22\n")
    # copy key docs/code references into workspace for recon? 
    # For T1 we point workspace to edgeag itself; for T2/T3 use /tmp.
    pass


def main() -> int:
    def session_body(workspace: str) -> dict:
        body = {
            "workspace": workspace,
            "max_turns": MAX_TURNS,
            "proxy_mode": PROXY_MODE,
        }
        if MODEL:
            body["model"] = MODEL
        return body

    print("=== edgeag e2e eval ===")
    print(f"BASE={BASE} MODEL={'<centag/edgeag default>' if not MODEL else MODEL} MODE={PROXY_MODE}")
    health = http_json("GET", "/healthz")
    print("healthz:", json.dumps(health, ensure_ascii=False))
    if not health.get("centag", {}).get("reachable"):
        print("FATAL: centag not reachable")
        return 2
    try:
        cfg = http_json("GET", "/api/v1/pc-agent/config")
        if isinstance(cfg, dict):
            ct = ((cfg.get("centag") or {}).get("timeout")) or ((cfg.get("proxyclaw") or {}).get("timeout"))
            print(f"config.llm_timeout={ct} proxy_mode={(cfg.get('centag') or cfg.get('proxyclaw') or {}).get('proxy_mode')}")
    except Exception as e:
        print("config probe skipped:", e)

    results: list[TaskResult] = []

    # Task 1 against real edgeag repo
    sid = http_json(
        "POST",
        "/api/v1/pc-agent/sessions",
        session_body("/Users/caijun/workspaces/edgeag"),
    )["id"]
    print(f"\n[T1] session={sid}")
    runner = SessionRunner(sid)
    t0 = time.time()
    try:
        ev = runner.run_prompt(TASKS[0]["prompt"])
        results.append(summarize(TASKS[0]["name"], TASKS[0]["prompt"], ev, t0))
    except Exception as e:
        results.append(TaskResult(name=TASKS[0]["name"], prompt=TASKS[0]["prompt"], error=str(e)))
    finally:
        runner.close()

    # Task 2/3 against isolated workspace
    prepare_workspace()
    # seed handler snippets into workspace for T3 readability without full repo copy
    os.makedirs(os.path.join(WORKSPACE, "internal/handler"), exist_ok=True)
    src_health = "/Users/caijun/workspaces/edgeag/internal/handler/handler.go"
    dst_health = os.path.join(WORKSPACE, "internal/handler/handler.go")
    try:
        with open(src_health, "r", encoding="utf-8") as f:
            content = f.read()
        # keep file manageable
        with open(dst_health, "w", encoding="utf-8") as f:
            f.write(content)
        with open(os.path.join(WORKSPACE, "README.md"), "w", encoding="utf-8") as f:
            f.write("# edgeag-e2e workspace\nFor agent coding/ops tasks.\n")
        os.makedirs(os.path.join(WORKSPACE, "docs"), exist_ok=True)
        with open("/Users/caijun/workspaces/edgeag/docs/configuration.md", "r", encoding="utf-8") as f:
            conf = f.read()
        with open(os.path.join(WORKSPACE, "docs/configuration.md"), "w", encoding="utf-8") as f:
            f.write(conf)
    except Exception as e:
        print("workspace seed warning:", e)

    for task in TASKS[1:]:
        sid = http_json(
            "POST",
            "/api/v1/pc-agent/sessions",
            session_body(WORKSPACE),
        )["id"]
        print(f"\n[{task['name']}] session={sid} workspace={WORKSPACE}")
        runner = SessionRunner(sid)
        t0 = time.time()
        try:
            ev = runner.run_prompt(task["prompt"])
            results.append(summarize(task["name"], task["prompt"], ev, t0))
        except Exception as e:
            results.append(TaskResult(name=task["name"], prompt=task["prompt"], error=str(e)))
        finally:
            runner.close()

    # Report
    print("\n======== EVALUATION REPORT ========")
    passed = 0
    for r in results:
        status = "PASS" if r.ok else "FAIL"
        if r.ok:
            passed += 1
        print(f"\n## {r.name}: {status} ({r.duration_s:.1f}s)")
        print(f"events: {dict(r.events)}")
        print(f"tools: {r.tools}")
        if r.tool_errors:
            print(f"tool_errors: {r.tool_errors}")
        if r.proxy_meta:
            print(f"proxy_meta: {r.proxy_meta[:3]}")
        if r.error_codes:
            print(f"error_codes: {r.error_codes}")
        if r.error:
            print(f"error: {r.error[:400]}")
        if r.messages:
            msg = r.messages[-1]
            print(f"assistant_tail:\n{msg[-1200:]}")

    # artifact checks for T2/T3
    print("\n## Artifact checks")
    lim = os.path.join(WORKSPACE, "ratelimit/limiter.go")
    limt = os.path.join(WORKSPACE, "ratelimit/limiter_test.go")
    runbook = os.path.join(WORKSPACE, "docs/runbook-edgeag.md")
    print(f"limiter.go exists: {os.path.exists(lim)}")
    print(f"limiter_test.go exists: {os.path.exists(limt)}")
    print(f"runbook exists: {os.path.exists(runbook)}")
    if os.path.exists(lim) and os.path.exists(limt):
        import subprocess

        p = subprocess.run(
            ["go", "test", "./ratelimit/", "-count=1"],
            cwd=WORKSPACE,
            capture_output=True,
            text=True,
        )
        print(f"go test exit={p.returncode}\n{p.stdout}\n{p.stderr}")

    out_path = os.path.join(WORKSPACE, "e2e_report.json")
    with open(out_path, "w", encoding="utf-8") as f:
        json.dump(
            [
                {
                    "name": r.name,
                    "ok": r.ok,
                    "duration_s": r.duration_s,
                    "events": dict(r.events),
                    "tools": r.tools,
                    "tool_errors": r.tool_errors,
                    "proxy_meta": r.proxy_meta,
                    "error": r.error,
                    "error_codes": r.error_codes,
                    "message": (r.messages[-1] if r.messages else ""),
                }
                for r in results
            ],
            f,
            ensure_ascii=False,
            indent=2,
        )
    print(f"\nreport written: {out_path}")
    print(f"summary: {passed}/{len(results)} tasks ok")
    return 0 if passed == len(results) else 1


if __name__ == "__main__":
    try:
        sys.exit(main())
    except urllib.error.URLError as e:
        print("HTTP error:", e)
        sys.exit(2)
