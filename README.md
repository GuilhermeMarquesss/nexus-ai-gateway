# Nexus AI Gateway

Gateway em Go para conversas com modelos locais. O gateway oferece um subconjunto de [Chat Completions da OpenAI](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) e seleciona o adaptador pelo alias solicitado.

```mermaid
flowchart LR
    C[Aplicação] -->|POST /v1/chat/completions| G[Gateway]
    G --> V[Validação e resolução do alias]
    V -->|POST /api/chat| O[Ollama local]
    V -->|POST /v1/chat/completions| P[Servidor local compatível]
```

**Uso local com chave Bearer obrigatória.** Mantenha as portas em loopback e use uma rede Docker confiável. O Compose publica apenas o gateway no host. O Ollama usa CPU por padrão neste ambiente e tem recursos de nuvem desativados.

## Primeira execução

Na raiz do repositório, com Go 1.27.5, Docker Desktop e Compose v2, execute os comandos abaixo. Na primeira execução, gere as duas chaves uma única vez. O quarto comando baixa o [Qwen2.5 0.5B](https://ollama.com/library/qwen2.5:0.5b) de aproximadamente 398 MB. Se já estiver no volume, basta subir os serviços.

```sh
go run ./cmd/keygen
go run ./cmd/keygen -admin
docker compose up -d --build
docker compose exec ollama ollama pull qwen2.5:0.5b
docker compose exec ollama ollama list
```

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

## Painel administrativo

Abra o [painel local](http://127.0.0.1:8091/admin/) e cole a chave de `.nexus/admin.secret`. Em uma instalação da fase 5, execute somente `go run ./cmd/keygen -admin` antes de reconstruir o gateway. No PowerShell, copie o segredo sem imprimi-lo no terminal.

```powershell
Get-Content -Raw .nexus/admin.secret | Set-Clipboard
```

Depois de entrar, limpe a área de transferência e mantenha o arquivo privado. A chave de inferência não abre o painel. Use **Sair** ao terminar.

- **Clientes** permite suspender chaves, editar o limite e escolher os aliases permitidos. O mínimo é 4.608 tokens. Desmarcar todos impede novas inferências. A redução de limite conserva consumo e reservas.
- **Modelos** permite ativar ou suspender aliases do YAML, inclusive como destino alternativo. As chamadas em andamento continuam. Um cliente sem política explícita pode utilizar todos os aliases ativos.
- **Auditoria** mostra as 100 alterações mais recentes. Antes de salvar, confira os campos do cartão. Salvar ou atualizar recarrega os dados de todos os cartões.

A API em `http://127.0.0.1:8091/admin/api` exige Bearer administrativo. Use `GET` para ler a revisão, clientes, modelos e auditoria. Use `PUT` com JSON e a revisão lida para salvar um item. Exemplos de corpos independentes para a revisão inicial:

```json
{"revision":0,"kind":"client","id":"local","enabled":true,"aliases":["local"],"limit_tokens":50000}
```

```json
{"revision":0,"kind":"model","id":"local-compat","enabled":false}
```

Uma edição desatualizada retorna 409. Atualize o painel e revise a mudança. A API retorna 503 se não conseguir gravar o diário. As políticas e a auditoria persistem em `policies` no Compose e em `.nexus/state/audit.jsonl` na execução nativa. O histórico precisa dos IDs e aliases originais para ser reaplicado. Suspenda itens pelo painel em vez de remover referências do registro. Mantenha uma única instância por diário.

## Chaves e saldo

O comando de provisionamento cria a chave privada em `.nexus/local.key` e registra apenas ID, hash SHA-256 e limite em `.nexus/clients`. Mantenha o diretório privado. O Compose monta o registro e o hash administrativo em modo leitura. O gateway recusa um registro vazio, ausente ou inválido. As sondas continuam públicas. Use HTTP apenas em ambiente local confiável.

Para adicionar um cliente, execute `go run ./cmd/keygen -id equipe -tokens 50000` e reinicie o gateway com `docker compose restart gateway`. A nova chave fica em `.nexus/equipe.key`. IDs e hashes precisam ser únicos. O limite padrão é 100.000 tokens por processo. **Reiniciar repõe todos os saldos.** Use uma única instância.

Consulte o saldo da própria chave no PowerShell com o cabeçalho do exemplo anterior.

```powershell
Invoke-RestMethod -Headers $headers -Uri http://127.0.0.1:8090/v1/usage
```

| Campo | Significado |
| --- | --- |
| `limit_tokens` | Orçamento inicial do cliente |
| `reported_tokens` | Tokens de entrada e saída confirmados pelo provedor |
| `reserved_tokens` | Reservas das chamadas em andamento |
| `unconfirmed_tokens` | Reservas retidas sem contagem final confiável, inclusive em falhas |
| `available_tokens` | Saldo para novas reservas |

Cada inferência válida exige 4.608 tokens disponíveis. O gateway pede até 512 tokens de saída e usa uma janela de referência de 4.096. Configure essa janela também no servidor compatível. Uma entrada longa pode ser truncada pelo provedor ou custar mais que a reserva. O gateway desconta o total informado, libera a diferença quando houver e bloqueia novas inferências se o saldo ficar abaixo da reserva. A cota é local, em tokens, sem conversão monetária.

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
fallbacks:
  local: local-compat
```

### Escolha do provedor

Troque `local` por `local-compat` no exemplo de conversa para usar a segunda integração. O Compose usa o mesmo modelo no Ollama pelas duas APIs. Cada alias pertence a um único mapa. Configurações antigas com apenas `models` continuam válidas.

| Mapa | Destino | Protocolo |
| --- | --- | --- |
| `models` | `endpoint` | [Ollama nativo](https://docs.ollama.com/api/chat) |
| `compatible_models` | `compatible_endpoint` | [Chat Completions local](https://docs.ollama.com/api/openai-compatibility) |

Para usar outro servidor local como [llama.cpp](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md), configure `compatible_endpoint` com `http://127.0.0.1:8080` no host ou `http://llama:8080` na rede do Compose. Forneça o servidor separadamente e use o nome que ele reconhece em `compatible_models`. O adaptador aceita uma escolha textual de índice zero com término `stop` ou `length`. Não envia credenciais.

### Circuito e recuperação

Em `fallbacks`, cada par autoriza um único desvio para todas as chaves da instância. No exemplo, `local` pode usar `local-compat` quando o circuito primário já estiver aberto ou em teste. Remova o mapa para desativar os desvios. Use apenas destinos autorizados a receber a conversa. O cliente não pode indicar URLs nem mudar essa política na requisição.

Após três falhas, o circuito abre por dez segundos. A próxima chamada elegível testa a recuperação. Aliases do mesmo modelo no mesmo adaptador compartilham o circuito. Uma chamada enviada nunca é repetida, inclusive se o fluxo SSE for interrompido. O alias devolvido continua sendo o solicitado.

O Compose usa duas APIs do mesmo Ollama. O desvio pode contornar uma falha de protocolo. Se o processo Ollama parar, ambos os caminhos ficam indisponíveis. Para usar um servidor independente, configure o destino compatível e confira o modelo e a política de privacidade.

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
| 401 | Chave ausente, inválida ou ambígua |
| 403 | Cliente suspenso ou acesso ao modelo negado |
| 429 | Saldo insuficiente para reservar uma inferência |
| 400 / 404 | Entrada inválida ou campo incompatível / alias desconhecido |
| 405 / 413 / 415 | Método incorreto / corpo grande / mídia incompatível |
| 502 | Provedor indisponível, modelo ausente, erro ou resposta inválida ou superior a 4 MiB |
| 503 | Nenhum circuito autorizado disponível. Nenhuma reserva de tokens foi feita |
| 504 | Prazo de inferência esgotado |

A desconexão cancela a chamada ao provedor e pode aparecer como 499 nos logs. O gateway não repete inferências. Confira o modelo instalado com `docker compose exec ollama ollama list` caso receba 502.

## Streaming e tokens

Em Bash, use `curl -N` para exibir os eventos conforme chegam. Troque o alias por `local-compat` para testar o adaptador compatível.

```sh
printf 'Authorization: Bearer %s\n' "$(cat .nexus/local.key)" | curl -H @- -N http://127.0.0.1:8090/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"Conte de um a cinco."}],"stream":true,"stream_options":{"include_usage":true}}'
```

A resposta usa `text/event-stream`. Cada evento `data:` contém um objeto `chat.completion.chunk` com o mesmo ID, alias e horário de criação. Concatene os valores de `choices[0].delta.content`. O primeiro trecho inclui o papel do assistente. O evento com `finish_reason` encerra o texto. Aguarde `data: [DONE]` para confirmar o sucesso.

Em JSON, `usage` acompanha a resposta. Em SSE, a opção `include_usage` acrescenta um evento com `choices: []` antes de `[DONE]` e mantém `usage: null` nos trechos anteriores. O gateway usa apenas contagens informadas pelo provedor. Soma entrada e saída para obter o total. Contagens ausentes, negativas ou inconsistentes resultam em `usage: null`. A contabilização por chave funciona mesmo sem exibir o consumo no SSE.

O prazo cobre o fluxo inteiro. O gateway limita a leitura do provedor a 4 MiB e cada linha ou evento a 256 KiB. Antes do primeiro trecho, falhas geram erros HTTP em JSON. Depois dele, o status permanece 200 e o gateway tenta enviar um evento com `error`. Trate qualquer encerramento sem `[DONE]` como incompleto. Fechar a conexão cancela a chamada.

## Observabilidade

Para incluir os serviços de diagnóstico, execute na raiz após provisionar as chaves:

```sh
docker compose -f compose.yaml -f compose.observability.yaml up -d --build
```

| Serviço | Uso |
| --- | --- |
| [Grafana](http://127.0.0.1:3002/d/nexus-ai) | Painel provisionado com dez consultas e acesso local de leitura |
| [Prometheus](http://127.0.0.1:9092) | Coleta a cada cinco segundos |
| [Jaeger](http://127.0.0.1:16687) | Selecione o serviço `nexus-ai-gateway` e procure o ID da requisição |
| [Métricas](http://127.0.0.1:8091/metrics) | Registro agregado de chat na porta administrativa |

Envie uma conversa SSE com o alias `local` para medir primeiro texto e geração nativa. A taxa usa o tempo de avaliação informado pelo Ollama. O adaptador compatível pode não fornecer esse tempo. O custo é expresso em tokens. Um fluxo interrompido pode ter HTTP 200 e resultado `interrupted`. Os serviços de diagnóstico são locais, sem autenticação. Não exponha suas portas à internet.

Veja o [benchmark reproduzível e os dados brutos](observability/README.md). Para desligar apenas os serviços de diagnóstico, use `docker compose -f compose.yaml -f compose.observability.yaml stop prometheus grafana jaeger` e recrie o gateway com `docker compose up -d --no-deps gateway` para desabilitar a exportação OTLP. A recriação repõe os saldos em memória.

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

[Plano](TASKS.md) · [Independência do Nexus Gateway](docs/adr/0001-independent-repository.md) · [Reaproveitamento](docs/adr/0002-reuse.md) · [Chat local](docs/adr/0003-local-chat.md) · [Provedores](docs/adr/0004-providers.md) · [Streaming e tokens](docs/adr/0005-streaming.md) · [Identidade e orçamento](docs/adr/0006-client-budgets.md) · [Roteamento](docs/adr/0007-routing.md) · [Administração](docs/adr/0008-administration.md) · [Observabilidade](docs/adr/0009-observability.md)
