# API de chat

[Início](../README.md) · [Execução local](setup.md) · [API](api.md) · [Administração](administration.md) · [Configuração](models.md) · [Operação](operations.md)

O gateway implementa um subconjunto textual de [Chat Completions](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create). Envie `Authorization: Bearer <chave de inferência>` e `Content-Type: application/json`. Consulte [os exemplos em Bash e PowerShell](setup.md) para carregar a chave local.

## Contrato HTTP

`POST /v1/chat/completions` aceita um objeto JSON em UTF-8, sem compressão, de até 1 MiB, com `Content-Type: application/json`.

| Campo | Regra |
| --- | --- |
| `model` | Alias obrigatório configurado no servidor |
| `messages` | De 1 a 128 objetos com `role` igual a `system`, `user` ou `assistant` e `content` textual com algum caractere além de espaços em branco |
| `stream` | Booleano opcional, padrão `false` |
| `stream_options` | Com `stream: true`, aceita `{"include_usage":true}` para solicitar contagens |

Campos desconhecidos são rejeitados. Ferramentas, imagens e parâmetros de amostragem não são aceitos. Exemplo ilustrativo de sucesso HTTP 200 com uma escolha e motivo de término `stop` ou `length`:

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
