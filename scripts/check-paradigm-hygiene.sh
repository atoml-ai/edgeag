#!/usr/bin/env bash
# 范式守卫：agentcore evolution 包（pkg/agentcore/evolution）内不得出现宿主专属逻辑。
# 命中下列标记即失败——范式资产只依赖「工具面/确认面注入 + 工具名即契约」。
set -uo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
pkg="$root/pkg/agentcore/evolution"

if [ ! -d "$pkg" ]; then
  echo "evolution 包不存在: $pkg" >&2
  exit 1
fi

fail=0
# 源码（非测试、非文档）中的宿主专属标记。
# 注：pipeline_weight/retry_policy 等为范式契约内的通用目标示例名，不算宿主专属。
for token in centag billing user_request_logs teamadmin xinshu; do
  hits=$(grep -Rni --include="*.go" --exclude="*_test.go" -e "$token" "$pkg" || true)
  if [ -n "$hits" ]; then
    echo "✗ evolution 包发现宿主专属标记 '$token':" >&2
    echo "$hits" >&2
    fail=1
  fi
done

# 源码不得 import 宿主模块。
if grep -Rn --include="*.go" --exclude="*_test.go" -e '"github.com/atoml-ai/centag' "$pkg" >/dev/null 2>&1; then
  echo "✗ evolution 包 import 了宿主模块" >&2
  fail=1
fi

if [ "$fail" -eq 0 ]; then
  echo "check-paradigm-hygiene: OK — evolution 包未发现宿主专属逻辑"
fi
exit "$fail"
