# Nexus AI Gateway

Gateway em Go para conversas com modelos locais. O gateway oferece um subconjunto de [Chat Completions da OpenAI](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) e seleciona o adaptador pelo alias solicitado.

```mermaid
flowchart LR
    C[Aplicação] -->|POST /v1/chat/completions| G[Gateway]
    G --> V[Validação e resolução do alias]
    V -->|POST /api/chat| O[Ollama local]
    V -->|POST /v1/chat/completions| P[Servidor local compatível]
```

**Uso local sem autenticação.** Mantenha as portas em loopback e use uma rede Docker confiável. O Compose publica apenas o gateway no host. O Ollama usa CPU por padrão neste ambiente e tem recursos de nuvem desativados.

## Primeira execução

Na raiz do repositório, com Docker Desktop e Compose v2, execute os comandos abaixo. O segundo baixa o [Qwen2.5 0.5B](https://ollama.com/library/qwen2.5:0.5b) de aproximadamente 398 MB. Se já estiver no volume, basta subir os serviços.

```sh
docker compose up -d --build
docker compose exec ollama ollama pull qwen2.5:0.5b
docker compose exec ollama ollama list
```

Em PowerShell, envie uma conversa e leia a resposta.

```powershell
$body = '{"model":"local","messages":[{"role":"user","content":"Quanto vale 2 + 2?"}],"stream":false}'
$result = Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8090/v1/chat/completions -ContentType application/json -Body $body
$result.choices[0].message.content
```

Em Bash, use curl.

```sh
curl -i http://127.0.0.1:8090/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"Quanto vale 2 + 2?"}]}'
```

Para parar mantendo os modelos, execute `docker compose stop`. Para retomar, use `docker compose up -d`.

## Configuração

O Compose monta [models.compose.yaml](models.compose.yaml) somente para leitura. Para executar fora do Docker com Go 1.27.5 e Ollama no host, instale o modelo no Ollama local e execute `go run ./cmd/gateway -config models.yaml`. As opções `-listen` e `-admin` controlam os endereços.

```yaml
endpoint: http://127.0.0.1:11434
timeout: 2m
models:
  local: qwen2.5:0.5b
compatible_endpoint: http://127.0.0.1:11434
compatible_models:
  local-compat: qwen2.5:0.5b
```

### Escolha do provedor

Troque `local` por `local-compat` no exemplo de conversa para usar a segunda integração. O Compose usa o mesmo modelo no Ollama pelas duas APIs. Cada alias pertence a um único mapa. Configurações antigas com apenas `models` continuam válidas.

| Mapa | Destino | Protocolo |
| --- | --- | --- |
| `models` | `endpoint` | [Ollama nativo](https://docs.ollama.com/api/chat) |
| `compatible_models` | `compatible_endpoint` | [Chat Completions local](https://docs.ollama.com/api/openai-compatibility) |

Para usar outro servidor local como [llama.cpp](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md), configure `compatible_endpoint` com `http://127.0.0.1:8080` no host ou `http://llama:8080` na rede do Compose. Forneça o servidor separadamente e use o nome que ele reconhece em `compatible_models`. O adaptador aceita uma escolha textual de índice zero com término `stop` ou `length`. Não envia credenciais.

### Regras de validação

- Use um documento YAML de até 64 KiB, sem campos extras, âncoras ou chaves duplicadas. Use aspas para nomes que o YAML interpretaria como números ou booleanos.
- O destino nativo deve ser exatamente `http://127.0.0.1:11434` ou `http://ollama:11434` (Compose). O prazo de inferência deve ser positivo e de até 10 minutos.
- Cada alias começa com uma letra ASCII ou número e aceita letras ASCII, números, ponto, hífen e sublinhado até 64 caracteres. Use nomes locais simples com tag opcional, sem caminho ou sufixo `cloud`. Reinicie o gateway após alterações. O cliente envia apenas o alias.

## Contrato HTTP

`POST /v1/chat/completions` aceita um objeto JSON em UTF-8, sem compressão, de até 1 MiB, com `Content-Type: application/json`.

| Campo | Regra |
| --- | --- |
| `model` | Alias obrigatório configurado no servidor |
| `messages` | De 1 a 128 objetos com `role` igual a `system`, `user` ou `assistant` e `content` textual com algum caractere além de espaços em branco |
| `stream` | Booleano opcional, padrão `false` |
| `stream_options` | Com `stream: true`, aceita `{"include_usage":true}` para solicitar contagens |

Campos desconhecidos são rejeitados. Ferramentas, imagens e parâmetros de amostragem ficam fora desta fase. Exemplo ilustrativo de sucesso HTTP 200 com uma escolha e motivo de término `stop` ou `length`:

```json
{
  "id": "chatcmpl-0123456789abcdef0123456789abcdef",
  "object": "chat.completion",
  "created": 1797600000,
  "model": "local",
  "usage": {"prompt_tokens": 12, "completion_tokens": 1, "total_tokens": 13},
  "choices": [{"index": 0, "message": {"role": "assistant", "content": "4"}, "finish_reason": "stop"}]
}
```

O campo `created` usa segundos Unix. O sufixo de `id` corresponde ao cabeçalho `X-Request-ID`. Exemplo de erro HTTP 404:

```json
{"error":{"message":"Unknown model alias.","type":"invalid_request_error","param":"model","code":"model_not_found"}}
```

| HTTP | Motivo |
| --- | --- |
| 400 / 404 | Entrada inválida ou campo incompatível / alias desconhecido |
| 405 / 413 / 415 | Método incorreto / corpo grande / mídia incompatível |
| 502 | Provedor indisponível, modelo ausente, erro ou resposta inválida ou superior a 4 MiB |
| 504 | Prazo de inferência esgotado |

A desconexão cancela a chamada ao provedor e pode aparecer como 499 nos logs. O gateway não repete inferências. Confira o modelo instalado com `docker compose exec ollama ollama list` caso receba 502.

## Streaming e tokens

Em Bash, use `curl -N` para exibir os eventos conforme chegam. Troque o alias por `local-compat` para testar o adaptador compatível.

```sh
curl -N http://127.0.0.1:8090/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"Conte de um a cinco."}],"stream":true,"stream_options":{"include_usage":true}}'
```

A resposta usa `text/event-stream`. Cada evento `data:` contém um objeto `chat.completion.chunk` com o mesmo ID, alias e horário de criação. Concatene os valores de `choices[0].delta.content`. O primeiro trecho inclui o papel do assistente. O evento com `finish_reason` encerra o texto. Aguarde `data: [DONE]` para confirmar o sucesso.

Em JSON, `usage` acompanha a resposta. Em SSE, a opção `include_usage` acrescenta um evento com `choices: []` antes de `[DONE]` e mantém `usage: null` nos trechos anteriores. O gateway usa apenas contagens informadas pelo provedor. Soma entrada e saída para obter o total. Contagens ausentes, negativas ou inconsistentes resultam em `usage: null`. O gateway não estima nem armazena consumo acumulado.

O prazo cobre o fluxo inteiro. O gateway limita a leitura do provedor a 4 MiB e cada linha ou evento a 256 KiB. Antes do primeiro trecho, falhas geram erros HTTP em JSON. Depois dele, o status permanece 200 e o gateway tenta enviar um evento com `error`. Trate qualquer encerramento sem `[DONE]` como incompleto. Fechar a conexão cancela a chamada.

## Operação e testes

Acesse [saúde pública](http://127.0.0.1:8090/healthz), [saúde administrativa](http://127.0.0.1:8091/healthz) e [prontidão](http://127.0.0.1:8091/readyz). A prontidão indica se o servidor aceita trabalho, independentemente do modelo. No encerramento, retorna 503 e o servidor aguarda até dez segundos pelas chamadas em andamento. Os logs de acesso incluem ID gerado, status e duração.

Os testes usam um servidor HTTP simulado e dispensam modelos e credenciais. O detector de corridas exige suporte a cgo e compilador C. A CI executa em Linux.

```sh
gofmt -l cmd internal
go vet ./...
go test ./...
go test -race ./...
docker compose config --quiet
```

Se o contêiner de build não reconhecer a autoridade certificadora do proxy Go, execute `go mod verify` e `go mod vendor` no host com acesso confiável e refaça o build. Atualize a cópia local após mudar dependências. Para falhas TLS no download do modelo, configure a cadeia de confiança do Ollama antes de repetir o download.

[Plano](TASKS.md) · [Independência do Nexus Gateway](docs/adr/0001-independent-repository.md) · [Reaproveitamento](docs/adr/0002-reuse.md) · [Chat local](docs/adr/0003-local-chat.md) · [Provedores](docs/adr/0004-providers.md) · [Streaming e tokens](docs/adr/0005-streaming.md)
