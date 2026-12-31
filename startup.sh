export SUPPLY_ENCRYPTION_KEY=$(openssl rand -hex 32)

export SUPPLY_ALLOW_PRIVATE_UPSTREAM=true
export PORT=3000
export SQLITE_PATH=./one-api.db

