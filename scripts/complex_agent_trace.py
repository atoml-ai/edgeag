#!/usr/bin/env python3
"""Run a complex edgeag agent task and record every SSE interaction for analysis."""

from __future__ import annotations

import json
import os
import threading
import time
import urllib.request
from collections import defaultdict
from dataclasses import dataclass, field, asdict
from typing import Any, Optional

BASE = os.environ.get("EDGEAG_URL", "http://127.0.0.1:20072")
WORKSPACE = os.environ.get("EDGEAG_WORKSPACE", "/tmp/edgeag-complex-ws")
PROXY_MODE = os.environ.get("CENTAG_PROXY_MODE", "transparent")
MAX_TURNS = int(os.environ.get("EDGEAG_MAX_TURNS", "40"))
TASK_TIMEOUT = int(os.environ.get("EDGEAG_TASK_TIMEOUT", "900"))
OUT_DIR = os.environ.get("EDGEAG_TRACE_DIR", "/tmp/edgeag-complex-trace")

PROMPT = """你是本地编码助手，请在当前 Go 工程 workspace 中完成一个端到端修复与增强任务（必须真实用工具，不要空想）：

## 背景
这是一个有缺陷的 notes API 脚手架（toy-notes）。

## 必做事项（按顺序验收）
1. 阅读 README、目录结构、internal/store、internal/api、cmd/app。
2. 运行 `go test ./...`，根据失败修复 `internal/store` 的 ID 生成 bug（必须保证至少连续创建 20 条笔记 ID 唯一）。
3. 再次 `go test ./...` 直到全部通过。
4. 新增 `internal/api/middleware.go`：实现 `RequestID` 中间件（响应头 `X-Request-ID`；若请求已有该头则复用）。
5. 修改 `cmd/app/main.go`：挂载该中间件到 `/notes`。
6. 新增 `internal/api/middleware_test.go`：至少 1 个单测覆盖「生成」与「复用」两种行为；`go test ./internal/api/ -count=1` 必须通过。
7. 新增 `docs/API.md`：用中文写清 POST/GET `/notes` 的请求/响应示例，并注明 RequestID 头。
8. 最后输出变更文件清单 + 测试结果摘要。

约束：优先 grep/read_file 定位；少做无意义的重复 list_dir；写文件/bash 需要权限时会有确认（测试环境会自动批准）。
"""


def http_json(method: str, path: str, body: Optional[dict] = None, timeout: int = 60) -> Any:
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(
        BASE + path,
        data=data,
        method=method,
        headers={"Content-Type": "application/json", "Accept": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        raw = resp.read().decode()
        return json.loads(raw) if raw else None


@dataclass
class TurnBucket:
    turn: int
    proxy_meta: list[dict] = field(default_factory=list)
    tools: list[dict] = field(default_factory=list)
    messages: list[str] = field(default_factory=list)
    errors: list[dict] = field(default_factory=list)
    events: list[str] = field(default_factory=list)
    t_start: float = 0.0
    t_end: float = 0.0


class Tracer:
    def __init__(self, session_id: str):
        self.session_id = session_id
        self.raw: list[dict] = []
        self.turns: dict[int, TurnBucket] = {}
        self.current_turn = 0
        self.ended = threading.Event()
        self.stop = threading.Event()
        self.lock = threading.Lock()
        self.t0 = time.time()
        self.thread = threading.Thread(target=self._sse, daemon=True)
        self.thread.start()
        time.sleep(0.4)

    def _bucket(self, turn: int) -> TurnBucket:
        if turn not in self.turns:
            self.turns[turn] = TurnBucket(turn=turn, t_start=time.time())
        return self.turns[turn]

    def _sse(self) -> None:
        req = urllib.request.Request(
            f"{BASE}/api/v1/pc-agent/events/{self.session_id}",
            headers={"Accept": "text/event-stream"},
        )
        try:
            with urllib.request.urlopen(req, timeout=TASK_TIMEOUT + 60) as resp:
                while not self.stop.is_set():
                    line = resp.readline()
                    if not line:
                        break
                    text = line.decode("utf-8", "replace").rstrip("\r\n")
                    if not text.startswith("data:"):
                        continue
                    try:
                        evt = json.loads(text[5:].lstrip())
                    except json.JSONDecodeError:
                        continue
                    self._on_event(evt)
        except Exception as e:
            with self.lock:
                self.raw.append({"type": "sse_error", "error": str(e), "ts": time.time()})
            self.ended.set()

    def _on_event(self, evt: dict) -> None:
        evt = dict(evt)
        evt["_ts"] = time.time()
        with self.lock:
            self.raw.append(evt)
        et = evt.get("type")
        turn = evt.get("turn")
        if isinstance(turn, int):
            self.current_turn = turn
        else:
            turn = self.current_turn
        b = self._bucket(turn)
        b.events.append(et or "?")

        if et == "turn_start":
            b.t_start = time.time()
            print(f"\n=== TURN {turn} start model={evt.get('model')} ===", flush=True)
        elif et == "turn_end":
            b.t_end = time.time()
            print(f"=== TURN {turn} end ({b.t_end - b.t_start:.1f}s) tools={len(b.tools)} ===", flush=True)
        elif et == "proxy_meta":
            meta = {
                "proxy_mode": evt.get("proxy_mode"),
                "pipeline_id": evt.get("pipeline_id"),
                "degraded": evt.get("degraded"),
                "bypass": evt.get("bypass"),
                "backend": evt.get("backend"),
                "model": evt.get("model"),
            }
            b.proxy_meta.append(meta)
            print(f"  [centag] mode={meta['proxy_mode']} pipeline={meta['pipeline_id']} model={meta['model']}", flush=True)
        elif et == "tool_permission_request":
            cid = evt.get("confirm_id")
            print(f"  [perm] {evt.get('tool_name')} id={cid}", flush=True)
            if cid:
                try:
                    http_json(
                        "POST",
                        f"/api/v1/pc-agent/sessions/{self.session_id}/confirm?confirm_id={cid}",
                        {"approved": True, "trust_tool": True, "reason": "trace auto-approve"},
                    )
                except Exception as e:
                    print(f"  [perm-error] {e}", flush=True)
        elif et == "tool_start":
            item = {"name": evt.get("tool_name"), "input": (evt.get("tool_input") or "")[:300], "phase": "start"}
            b.tools.append(item)
            print(f"  [edgeag-tool] START {item['name']} input={item['input'][:120]}", flush=True)
        elif et == "tool_end":
            item = {
                "name": evt.get("tool_name"),
                "is_error": bool(evt.get("is_error")),
                "result": (evt.get("tool_result") or "")[:500],
                "phase": "end",
            }
            b.tools.append(item)
            flag = "ERR" if item["is_error"] else "ok"
            print(f"  [edgeag-tool] END {item['name']} {flag} result={item['result'][:160]!r}", flush=True)
        elif et == "message_update" and evt.get("content"):
            b.messages.append(evt["content"])
        elif et == "error":
            err = {
                "error": evt.get("error"),
                "error_code": evt.get("error_code"),
                "retryable": evt.get("retryable"),
                "can_resume": evt.get("can_resume"),
            }
            b.errors.append(err)
            print(f"  [error] {err}", flush=True)
        elif et == "agent_end":
            self.ended.set()

    def run(self, prompt: str) -> None:
        http_json("POST", "/api/v1/pc-agent/prompt", {"session_id": self.session_id, "content": prompt})
        if not self.ended.wait(timeout=TASK_TIMEOUT):
            raise TimeoutError(f"timeout after {TASK_TIMEOUT}s")
        time.sleep(0.5)

    def close(self) -> None:
        self.stop.set()
        try:
            http_json("DELETE", f"/api/v1/pc-agent/sessions/{self.session_id}")
        except Exception:
            pass


def analyze(tracer: Tracer) -> dict:
    turns_out = []
    findings = []
    tool_err_count = 0
    list_dir_count = 0
    bash_count = 0
    write_count = 0
    fallback_bash = 0

    for t in sorted(tracer.turns):
        b = tracer.turns[t]
        starts = [x for x in b.tools if x.get("phase") == "start"]
        ends = [x for x in b.tools if x.get("phase") == "end"]
        for e in ends:
            if e.get("is_error"):
                tool_err_count += 1
            name = e.get("name") or ""
            if name == "list_dir":
                list_dir_count += 1
            if name == "bash":
                bash_count += 1
            if name in ("write_file", "edit_file"):
                write_count += 1
        for s in starts:
            inp = s.get("input") or ""
            if "fallback_bash" in (s.get("name") or "") or "→" in inp or "用户请求" in inp:
                fallback_bash += 1
            # confirm_id style in tool id isn't here; check raw
        dur = 0.0
        if b.t_end and b.t_start:
            dur = b.t_end - b.t_start
        msg = "".join(b.messages)
        turns_out.append(
            {
                "turn": t,
                "duration_s": round(dur, 2),
                "proxy_meta": b.proxy_meta,
                "tool_starts": [x.get("name") for x in starts],
                "tool_ends": [{"name": x.get("name"), "is_error": x.get("is_error")} for x in ends],
                "errors": b.errors,
                "message_chars": len(msg),
                "message_tail": msg[-400:],
                "event_seq": b.events,
            }
        )

    for evt in tracer.raw:
        if evt.get("type") == "tool_permission_request" and str(evt.get("confirm_id", "")).startswith("fallback_bash"):
            fallback_bash += 1
            findings.append(
                {
                    "severity": "P1",
                    "kind": "bug",
                    "title": "text→bash 误触发仍出现",
                    "detail": f"confirm_id={evt.get('confirm_id')} tool={evt.get('tool_name')}",
                }
            )

    # heuristics
    if list_dir_count >= 6:
        findings.append(
            {
                "severity": "P2",
                "kind": "optimization",
                "title": "list_dir 过多，勘察可能空转",
                "detail": f"list_dir={list_dir_count}",
            }
        )
    if tool_err_count:
        findings.append(
            {
                "severity": "P1",
                "kind": "defect",
                "title": "工具基础设施失败",
                "detail": f"tool_end is_error count={tool_err_count}",
            }
        )

    # duplicate consecutive list_dir in same turn
    for tinfo in turns_out:
        names = tinfo["tool_starts"]
        for i in range(1, len(names)):
            if names[i] == names[i - 1] == "list_dir":
                findings.append(
                    {
                        "severity": "P2",
                        "kind": "optimization",
                        "title": "同轮重复 list_dir",
                        "detail": f"turn={tinfo['turn']}",
                    }
                )
                break

    # turn must be present (including turn=0); permission/message too
    turn_required = (
        "turn_start",
        "turn_end",
        "tool_start",
        "tool_end",
        "proxy_meta",
        "message_start",
        "message_end",
        "tool_permission_request",
    )
    missing_turn = sum(1 for e in tracer.raw if e.get("type") in turn_required and "turn" not in e)
    if missing_turn:
        findings.append(
            {
                "severity": "P0",
                "kind": "defect",
                "title": "部分事件缺少 turn 字段",
                "detail": f"count={missing_turn}",
            }
        )
    # bash non-zero exit should expose exit_code and not is_error
    for e in tracer.raw:
        if e.get("type") != "tool_end" or e.get("tool_name") != "bash":
            continue
        result = e.get("tool_result") or ""
        if isinstance(result, str) and result.startswith("exit code:") and e.get("is_error"):
            findings.append(
                {
                    "severity": "P1",
                    "kind": "defect",
                    "title": "bash 非零退出仍标 is_error",
                    "detail": f"turn={e.get('turn')} exit_code={e.get('exit_code')}",
                }
            )
            break
        if isinstance(result, str) and result.startswith("exit code:") and e.get("exit_code") is None:
            findings.append(
                {
                    "severity": "P1",
                    "kind": "defect",
                    "title": "bash 非零退出缺少 exit_code",
                    "detail": f"turn={e.get('turn')}",
                }
            )
            break

    # artifact checks
    artifacts = {
        "middleware.go": os.path.exists(os.path.join(WORKSPACE, "internal/api/middleware.go")),
        "middleware_test.go": os.path.exists(os.path.join(WORKSPACE, "internal/api/middleware_test.go")),
        "API.md": os.path.exists(os.path.join(WORKSPACE, "docs/API.md")),
    }
    import subprocess

    p = subprocess.run(["go", "test", "./...", "-count=1"], cwd=WORKSPACE, capture_output=True, text=True)
    artifacts["go_test_exit"] = p.returncode
    artifacts["go_test_out"] = (p.stdout + p.stderr)[-1500:]

    if p.returncode != 0:
        findings.append(
            {
                "severity": "P0",
                "kind": "task_fail",
                "title": "go test 未全部通过",
                "detail": artifacts["go_test_out"][:400],
            }
        )
    for k, v in artifacts.items():
        if k.endswith(".go") or k.endswith(".md"):
            if not v:
                findings.append(
                    {
                        "severity": "P0",
                        "kind": "task_fail",
                        "title": f"缺少产物 {k}",
                        "detail": "",
                    }
                )

    # check ID uniqueness fix
    mem = open(os.path.join(WORKSPACE, "internal/store/memory.go"), encoding="utf-8").read()
    if "seq%10" in mem or "rune('0'" in mem:
        findings.append(
            {
                "severity": "P0",
                "kind": "task_fail",
                "title": "ID 生成 bug 可能未修",
                "detail": "memory.go still contains buggy pattern",
            }
        )

    summary = {
        "turns": len(turns_out),
        "list_dir": list_dir_count,
        "bash": bash_count,
        "writes": write_count,
        "tool_errors": tool_err_count,
        "fallback_bash": fallback_bash,
        "duration_s": round(time.time() - tracer.t0, 1),
        "artifacts": {k: v for k, v in artifacts.items() if k != "go_test_out"},
        "go_test_ok": p.returncode == 0,
    }
    return {"summary": summary, "turns": turns_out, "findings": findings, "go_test_out": artifacts["go_test_out"]}


def main() -> int:
    os.makedirs(OUT_DIR, exist_ok=True)
    print("healthz", http_json("GET", "/healthz"))
    try:
        print("config", {k: http_json("GET", "/api/v1/pc-agent/config").get(k) for k in ("centag", "tools", "agent")})
    except Exception as e:
        print("config skip", e)

    body = {"workspace": WORKSPACE, "max_turns": MAX_TURNS, "proxy_mode": PROXY_MODE}
    sess = http_json("POST", "/api/v1/pc-agent/sessions", body)
    print("session", sess)
    sid = sess["id"]
    tracer = Tracer(sid)
    try:
        tracer.run(PROMPT)
    finally:
        analysis = analyze(tracer)
        with open(os.path.join(OUT_DIR, "raw_events.jsonl"), "w", encoding="utf-8") as f:
            for e in tracer.raw:
                f.write(json.dumps(e, ensure_ascii=False) + "\n")
        with open(os.path.join(OUT_DIR, "analysis.json"), "w", encoding="utf-8") as f:
            json.dump(analysis, f, ensure_ascii=False, indent=2)
        tracer.close()

    print("\n======== TRACE SUMMARY ========")
    print(json.dumps(analysis["summary"], ensure_ascii=False, indent=2))
    print("\n======== FINDINGS ========")
    for i, fnd in enumerate(analysis["findings"], 1):
        print(f"{i}. [{fnd['severity']}/{fnd['kind']}] {fnd['title']}: {fnd['detail'][:200]}")
    print("\n======== PER-TURN ========")
    for t in analysis["turns"]:
        print(
            f"turn={t['turn']} dur={t['duration_s']}s tools={t['tool_starts']} "
            f"errs={len(t['errors'])} msg_chars={t['message_chars']} meta={t['proxy_meta'][:1]}"
        )
    print(f"\ntrace dir: {OUT_DIR}")
    return 0 if analysis["summary"].get("go_test_ok") and not any(f["kind"] == "task_fail" for f in analysis["findings"]) else 1


if __name__ == "__main__":
    raise SystemExit(main())
