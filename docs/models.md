# Modelos e roteamento

[Início](../README.md) · [Execução local](setup.md) · [API](api.md) · [Administração](administration.md) · [Configuração](models.md) · [Operação](operations.md)

O operador escolhe os modelos e os destinos autorizados. O cliente informa um alias. Veja também [os limites por chave](administration.md#chaves-e-saldo).

## Configuração

O Compose monta [models.compose.yaml](../models.compose.yaml) somente para leitura. Para executar fora do Docker com Go 1.27.5 e Ollama no host, instale o modelo no Ollama local e execute `go run ./cmd/gateway -config models.yaml`. As opções `-listen` e `-admin` controlam os endereços.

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

Troque `local` por `local-compat` no [exemplo de conversa](setup.md) para usar a segunda integração. O Compose usa o mesmo modelo no Ollama pelas duas APIs. Cada alias pertence a um único mapa. Configurações antigas com apenas `models` continuam válidas.

| Mapa | Destino | Protocolo |
| --- | --- | --- |
| `models` | `endpoint` | [Ollama nativo](https://docs.ollama.com/api/chat) |
| `compatible_models` | `compatible_endpoint` | [Chat Completions local](https://docs.ollama.com/api/openai-compatibility) |

Para usar outro servidor local como [llama.cpp](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md), configure `compatible_endpoint` com `http://127.0.0.1:8080` no host ou `http://llama:8080` na rede do Compose. Forneça o servidor separadamente e use o nome que ele reconhece em `compatible_models`. O adaptador aceita uma escolha textual de índice zero com término `stop` ou `length`. Não envia credenciais.

### Circuito e recuperação

Em `fallbacks`, cada par autoriza um único desvio. A chave precisa ter acesso ao alias solicitado e ao alternativo. No exemplo, `local` pode usar `local-compat` quando o circuito primário já estiver aberto ou em teste. Remova o mapa para desativar os desvios. Use apenas destinos autorizados a receber a conversa. O cliente não pode indicar URLs nem mudar essa política na requisição.

Após três falhas, o circuito abre por dez segundos. A próxima chamada elegível testa a recuperação. Aliases do mesmo modelo no mesmo adaptador compartilham o circuito. Uma chamada enviada nunca é repetida, inclusive se o fluxo SSE for interrompido. O alias devolvido continua sendo o solicitado.

O Compose usa duas APIs do mesmo Ollama. O desvio pode contornar uma falha de protocolo. Se o processo Ollama parar, ambos os caminhos ficam indisponíveis. Para usar um servidor independente, configure o destino compatível e confira o modelo e a política de privacidade.

### Regras de validação

- Use um documento YAML de até 64 KiB, sem campos extras, âncoras ou chaves duplicadas. Use aspas para nomes que o YAML interpretaria como números ou booleanos.
- O destino nativo deve ser exatamente `http://127.0.0.1:11434` ou `http://ollama:11434` (Compose). O prazo de inferência deve ser positivo e de até 10 minutos.
- Cada alias começa com uma letra ASCII ou número e aceita letras ASCII, números, ponto, hífen e sublinhado até 64 caracteres. Use nomes locais simples com tag opcional, sem caminho ou sufixo `cloud`. Reinicie o gateway após alterações. O cliente envia apenas o alias.
