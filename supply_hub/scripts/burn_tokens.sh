#!/usr/bin/env bash
# 调用 deepseek 主站消耗 token：固定请求 20 次，记录每次的 HTTP 状态与 usage。
#
# 用法：
#   export DEEPSEEK_API_KEY='sk-xxxx'
#   ./burn_tokens.sh
#
# 可选环境变量：
#   DEEPSEEK_BASE_URL   默认 https://v8.alltokenapi.com/v1
#   DEEPSEEK_MODEL      默认 deepseek-flash
#   DEEPSEEK_PROMPT     提示词，默认 "用大约300字介绍一下中国的二十四节气。"
#   DEEPSEEK_MAX_TOKENS 每次回复上限，默认 512
#   DEEPSEEK_RUNS       执行次数，默认 20
set -u

BASE_URL="${DEEPSEEK_BASE_URL:-https://v8.alltokenapi.com/v1}"
MODEL="${DEEPSEEK_MODEL:-deepseek-flash}"
PROMPT="${DEEPSEEK_PROMPT:-用大约300字介绍一下中国的二十四节气。}"
MAX_TOKENS="${DEEPSEEK_MAX_TOKENS:-512}"
RUNS="${DEEPSEEK_RUNS:-20}"

if [ -z "${DEEPSEEK_API_KEY:-}" ]; then
  echo "请先设置环境变量 DEEPSEEK_API_KEY，例如: export DEEPSEEK_API_KEY='sk-xxxx'" >&2
  exit 1
fi

tmp_body="$(mktemp)"
trap 'rm -f "$tmp_body"' EXIT

tot_prompt=0; tot_completion=0; tot_total=0; ok_count=0; fail_count=0

# 用 jq 构造请求体，避免提示词里的引号/换行破坏 JSON
payload="$(jq -nc --arg m "$MODEL" --arg p "$PROMPT" --argjson mt "$MAX_TOKENS" \
  '{model:$m, messages:[{role:"user",content:$p}], max_tokens:$mt, stream:false}')"

for i in $(seq 1 "$RUNS"); do
  resp="$(curl -sS -m 120 -w $'\n%{http_code}' \
    -X POST "$BASE_URL/chat/completions" \
    -H "Authorization: Bearer $DEEPSEEK_API_KEY" \
    -H "Content-Type: application/json" \
    -d "$payload" 2>&1)" || true
  # curl 失败时可能没有状态码行，此时 http 置 000、body 为错误信息
  http="$(printf '%s' "$resp" | tail -n 1)"
  body="$(printf '%s' "$resp" | sed '$d')"
  case "$http" in
    [0-9][0-9][0-9]) ;;
    *) body="$resp"; http="000" ;;
  esac

  if [ "$http" = "200" ]; then
    p="$(printf '%s' "$body" | jq -r '.usage.prompt_tokens // 0' 2>/dev/null || echo 0)"
    c="$(printf '%s' "$body" | jq -r '.usage.completion_tokens // 0' 2>/dev/null || echo 0)"
    t="$(printf '%s' "$body" | jq -r '.usage.total_tokens // 0' 2>/dev/null || echo 0)"
    tot_prompt=$((tot_prompt + p)); tot_completion=$((tot_completion + c)); tot_total=$((tot_total + t))
    ok_count=$((ok_count + 1))
    printf '[%2d/%d] 200 prompt=%s completion=%s total=%s\n' "$i" "$RUNS" "$p" "$c" "$t"
  else
    fail_count=$((fail_count + 1))
    err="$(printf '%s' "$body" | jq -r '.error.message // .message // empty' 2>/dev/null || true)"
    [ -n "$err" ] || err="$(printf '%s' "$body" | head -c 300 | tr '\n' ' ')"
    printf '[%2d/%d] HTTP %s 失败: %s\n' "$i" "$RUNS" "$http" "$err"
  fi
done

echo "----------------------------------------"
echo "完成: 成功 ${ok_count} 次, 失败 ${fail_count} 次"
echo "累计 prompt_tokens=${tot_prompt}, completion_tokens=${tot_completion}, total_tokens=${tot_total}"
exit 0
