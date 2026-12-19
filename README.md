# Nexus AI Gateway

[![Go 1.27.5](https://img.shields.io/badge/Go-1.27.5-007D9C?logo=go&logoColor=white)](go.mod)
[![Docker Compose](https://img.shields.io/badge/Docker-Compose-2468B4?logo=docker&logoColor=white)](compose.yaml)
[![CI com GitHub Actions](https://img.shields.io/badge/CI-GitHub_Actions-374151?logo=githubactions&logoColor=white)](.github/workflows/ci.yml)
[![OpenTelemetry](https://img.shields.io/badge/Traces-OpenTelemetry-6954A0?logo=opentelemetry&logoColor=white)](docs/adr/0009-observability.md)
[![Licença MIT](https://img.shields.io/badge/Licen%C3%A7a-MIT-087F69)](LICENSE)

**Gateway em Go para compartilhar modelos de linguagem locais entre aplicações, com permissões e orçamento de tokens por cliente.**

Cada aplicação chama `POST /v1/chat/completions` usando uma chave e um alias como `local`. O Nexus verifica o saldo, escolhe um destino autorizado e entrega a resposta em JSON ou por streaming SSE. Você pode trocar o modelo por configuração sem alterar o código dos clientes.

[Executar localmente](#executar-localmente) · [Arquitetura](#arquitetura) · [Benchmark](#benchmark) · [API](docs/api.md) · [Decisões técnicas](docs/adr/)

![Grafana com doze chamadas de chat, consumo de tokens, tempo até o primeiro texto e taxa de geração](docs/images/grafana.png)

*Demonstração local com 12 conversas e 958 tokens confirmados. O painel mostra métricas agregadas. O benchmark abaixo usa uma rodada separada.*

## Benchmark

**Quanto tempo o gateway acrescenta até o primeiro texto?** Na rodada com os serviços já inicializados, a diferença entre as medianas foi de **+0,673 ms**.

| Caminho | Primeiro texto SSE · mediana | Resposta completa · mediana |
| --- | ---: | ---: |
| Ollama direto | 18,495 ms | 526,262 ms |
| Via Nexus | 19,168 ms | 519,999 ms |

Foram 10 pares de chamadas sequenciais após aquecimento, alternando a ordem dos caminhos. O Qwen2.5 0.5B rodou em CPU em um Ryzen 5 5500 e gerou 38 tokens por resposta. As durações totais se sobrepõem. A amostra não permite concluir que o gateway acelere a geração nem prever a capacidade sob concorrência.

[Reproduzir o benchmark](observability/README.md) · [Inspecionar os dados brutos](observability/benchmark-stable.csv) · [Ver o cliente de medição em Go](cmd/bench/main.go)

## Arquitetura

```mermaid
flowchart TD
    App["Aplicação · Chat Completions"] --> Auth["Chave Bearer e permissões"]
    Admin["Painel administrativo"] -.->|Políticas| Auth
    Auth --> Route["Alias e circuit breaker"]
    Route --> Budget["Reserva de tokens por cliente"]
    Budget --> Native["Adaptador Ollama"]
    Budget --> Compat["Adaptador compatível com OpenAI"]
    Native -->|JSON ou NDJSON| Output["Resposta JSON ou SSE e ajuste do saldo"]
    Compat -->|JSON ou SSE| Output
    Output --> App
    Output -.->|Métricas| Prom["Prometheus e Grafana"]
    Output -.->|Traces OpenTelemetry| Trace["Jaeger"]
```

O Compose usa as duas APIs do mesmo Ollama. Para ter um destino independente, configure o segundo adaptador com [outro servidor local compatível](docs/models.md).

### Três decisões de engenharia

- **Concorrência e saldo.** Duas chamadas simultâneas poderiam gastar os mesmos tokens. O gateway reserva o saldo sob um bloqueio por cliente, libera o bloqueio antes da inferência e reconcilia o uso uma única vez. [Teste de reservas concorrentes](internal/auth/accounts_test.go)
- **Fallback sem repetir uma inferência.** Se a conexão cair, o provedor pode já ter executado a chamada. O gateway só escolhe a alternativa antes do envio, quando o circuito primário recusa a chamada e a política autoriza o desvio. [Testes de roteamento](internal/chat/routing_test.go)
- **Streaming interrompido.** Um HTTP 200 pode chegar antes de uma falha. O cliente confirma o término com `[DONE]`. A desconexão cancela a chamada ao provedor e a telemetria distingue um fluxo interrompido de uma resposta completa. [Testes de streaming](internal/chat/stream_test.go)

## Administração e rastreamento

| Controle de acesso | Traces de inferência |
| --- | --- |
| [![Painel com saldo e modelos permitidos para o cliente local](docs/images/admin.png)](docs/images/admin.png) | [![Jaeger com as durações das doze chamadas de demonstração](docs/images/jaeger.png)](docs/images/jaeger.png) |
| [Gerenciar chaves, limites e permissões](docs/administration.md) | [Investigar latência com OpenTelemetry](docs/operations.md) |

## Executar localmente

Na raiz do projeto, com **Go 1.27.5**, **Docker** e **Compose v2**, gere as duas chaves uma única vez e inicie os serviços.

```sh
go run ./cmd/keygen
go run ./cmd/keygen -admin
docker compose up -d --build
```

Quando o Ollama estiver pronto, baixe o modelo de aproximadamente 398 MB se ele ainda não estiver no volume.

```sh
docker compose exec ollama ollama pull qwen2.5:0.5b
```

Envie uma conversa em Bash. O exemplo lê a chave local sem incluí-la no histórico do terminal.

```sh
printf 'Authorization: Bearer %s\n' "$(cat .nexus/local.key)" | curl -N -H @- \
  -H 'Content-Type: application/json' \
  -d '{"model":"local","messages":[{"role":"user","content":"Conte de um a cinco."}],"stream":true,"stream_options":{"include_usage":true}}' \
  http://127.0.0.1:8090/v1/chat/completions
```

A resposta chega em eventos `data:`. O último objeto JSON traz o consumo quando o provedor o informa. O fluxo termina com `data: [DONE]`.

[Exemplos em PowerShell e Bash](docs/setup.md) · [Painel local](http://127.0.0.1:8091/admin/) · [Ativar Grafana, Prometheus e Jaeger](docs/operations.md)

## Escopo e limites

- A API implementa um [subconjunto textual de Chat Completions](docs/api.md). Não aceita imagens, ferramentas ou parâmetros de amostragem.
- O orçamento usa tokens. Políticas e auditoria persistem em disco. **Reiniciar o processo repõe os saldos**. Use uma única instância.
- Mantenha os serviços em loopback e em uma rede confiável. As interfaces de observabilidade são locais e não exigem autenticação.

## Testes e documentação

Os testes usam provedores HTTP simulados e dispensam chaves reais, modelos e APIs pagas. O detector de corridas exige cgo e um compilador C.

```sh
go vet ./...
go test ./...
go test -race ./...
```

[Workflow de CI](.github/workflows/ci.yml) · [Configuração de modelos](docs/models.md) · [Operação e diagnóstico](docs/operations.md) · [Plano de implementação](TASKS.md) · [Licença MIT](LICENSE)
