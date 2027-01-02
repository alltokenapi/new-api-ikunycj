# 凭据加密密钥：首次运行生成并保存到本地文件，之后每次复用，避免重启后无法解密已保存的上游令牌。
# 已显式设置 SUPPLY_ENCRYPTION_KEY 时沿用环境变量；也可用 SUPPLY_ENCRYPTION_KEY_FILE 指定密钥文件路径。
SUPPLY_KEY_FILE="${SUPPLY_ENCRYPTION_KEY_FILE:-./.supply_encryption_key}"
if [ -z "${SUPPLY_ENCRYPTION_KEY:-}" ]; then
  if [ ! -s "$SUPPLY_KEY_FILE" ]; then
    (umask 077 && openssl rand -hex 32 > "$SUPPLY_KEY_FILE")
  fi
  SUPPLY_ENCRYPTION_KEY="$(cat "$SUPPLY_KEY_FILE")"
  export SUPPLY_ENCRYPTION_KEY
fi

export SUPPLY_ALLOW_PRIVATE_UPSTREAM=true
export PORT=3000
export SQLITE_PATH=./one-api.db
