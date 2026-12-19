# Execução local

[Início](../README.md) · [Execução local](setup.md) · [API](api.md) · [Administração](administration.md) · [Configuração](models.md) · [Operação](operations.md)

O exemplo usa o Ollama em CPU. O gateway e o modelo ficam na rede do Compose. O host acessa as portas 8090 e 8091 pelo loopback.

## Primeira execução

Na raiz do repositório, com Go 1.27.5, Docker Desktop e Compose v2, execute os comandos abaixo. Na primeira execução, gere as duas chaves uma única vez. O comando `ollama pull` baixa o [Qwen2.5 0.5B](https://ollama.com/library/qwen2.5:0.5b) de aproximadamente 398 MB. Se o modelo já estiver no volume, pule o download. Se as chaves já existirem, pule os respectivos comandos `keygen`.

```sh
go run ./cmd/keygen
go run ./cmd/keygen -admin
docker compose up -d --build
docker compose exec ollama ollama pull qwen2.5:0.5b
docker compose exec ollama ollama list
```

Aguarde o Ollama iniciar antes de baixar o modelo. Confira se `ollama list` mostra `qwen2.5:0.5b`. Para verificar o gateway, abra [a sonda de saúde](http://127.0.0.1:8090/healthz). Ela deve retornar `ok`.

Em PowerShell, envie uma conversa e leia a resposta.

```powershell
$headers = @{Authorization = "Bearer $(Get-Content -Raw .nexus/local.key)"}
$body = '{"model":"local","messages":[{"role":"user","content":"Quanto vale 2 + 2?"}],"stream":false}'
$result = Invoke-RestMethod -Headers $headers -Method Post -Uri http://127.0.0.1:8090/v1/chat/completions -ContentType application/json -Body $body
$result.choices[0].message.content
```

Em Bash, use curl.

```sh
printf 'Authorization: Bearer %s\n' "$(cat .nexus/local.key)" | curl -H @- -i http://127.0.0.1:8090/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"Quanto vale 2 + 2?"}]}'
```

Para parar mantendo os modelos, execute `docker compose stop`. Para retomar, use `docker compose up -d`.
