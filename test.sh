for i in $(seq 1 20); do
  curl -sS 'http://127.0.0.1:3000/v1/chat/completions' \
    -H 'Content-Type: application/json' \
    -H 'Authorization: Bearer sk-Ap9o8DIVYbiVSI7ILZhTtmkkWHHPMs0c0eqRBGkXpvgjJlxk' \
    -d '{"model":"deepseek-flash","messages":[{"role":"user","content":"hello"}],"max_tokens":16}'
  echo ''
done

