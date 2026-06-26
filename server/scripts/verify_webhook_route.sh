#!/usr/bin/env bash
# 回歸守門 — 驗證 build 出的 server binary 確實包含 webhook 路由。
#
# 背景 (2026-06-26 生產事故):
#   multica-backend v0.3.10 從 main-lifecom 自建線 build,該線從沒整合 upstream
#   webhook commit 9418d2a2,導致 /api/webhooks/autopilots/{token} 路由整套從
#   binary 消失 → LINE inbound 斷線 37 分鐘。
#
# 用途: CI / cloudbuild build 完跑此腳本,缺 webhook 路由直接 exit 1 讓 build 失敗。
#   這比 Go integration test 可靠 — 後者需連 DB,無 DB 環境會全 skip 攔不到回歸。
#
# 用法:
#   bash scripts/verify_webhook_route.sh [binary_path]
#   預設 binary_path = ./server (Dockerfile build 產物) 或 build 一個臨時的。

set -euo pipefail

BINARY="${1:-}"
TMP_BUILT=""

if [ -z "$BINARY" ]; then
  # 沒給 binary 就現場 build 一個臨時的來驗
  TMP_BUILT="$(mktemp -d)/server"
  echo "[verify] 沒指定 binary,現場 build: $TMP_BUILT"
  go build -o "$TMP_BUILT" ./cmd/server/
  BINARY="$TMP_BUILT"
fi

if [ ! -f "$BINARY" ]; then
  echo "[verify] ❌ binary 不存在: $BINARY"
  exit 1
fi

FAIL=0

# 必須存在的關鍵路由/符號字串 (webhook 子系統)
declare -a REQUIRED=(
  "/api/webhooks/autopilots/"   # webhook inbound 路由 (命脈,LINE→ADO 靠它)
)

for needle in "${REQUIRED[@]}"; do
  CNT=$(strings "$BINARY" 2>/dev/null | grep -c -- "$needle" || true)
  if [ "$CNT" -gt 0 ]; then
    echo "[verify] ✅ 找到 '$needle' (命中 $CNT)"
  else
    echo "[verify] ❌ 缺少 '$needle' — webhook 路由漂掉了 (base 漂移回歸!)"
    FAIL=1
  fi
done

# 清臨時 binary
[ -n "$TMP_BUILT" ] && rm -f "$TMP_BUILT" 2>/dev/null || true

if [ "$FAIL" -ne 0 ]; then
  echo "[verify] 🛑 BUILD GATE FAILED — 此 binary 缺 webhook 路由,禁止部署。"
  echo "[verify]    根因多為 build source 線缺 upstream webhook commit (9418d2a2)。"
  echo "[verify]    參考 skill: multica-selfhost-cutover §5c (base 漂移=整功能消失)。"
  exit 1
fi

echo "[verify] ✅ 全部關鍵路由都在 binary,build gate 通過。"
