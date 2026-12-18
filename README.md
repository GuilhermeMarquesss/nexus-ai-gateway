# Nexus AI Gateway

Gateway em Go para conectar aplicações a modelos de linguagem por uma API comum. O primeiro objetivo é permitir que um cliente envie uma conversa para um modelo local do Ollama usando o formato de Chat Completions da OpenAI.

## Estado atual

A base do projeto inclui um servidor HTTP local e uma verificação de saúde. A integração com modelos está planejada para a primeira etapa. O servidor ainda não processa conversas.

## Arquitetura planejada

```mermaid
flowchart LR
    C[Aplicação] -->|POST /v1/chat/completions| G[Nexus AI Gateway]
    G --> R[Seleção de modelo]
    R --> O[Adaptador Ollama]
    O --> M[Modelo local]
```

A aplicação usará um nome lógico de modelo. O gateway resolverá esse nome por configuração e encaminhará a chamada ao provedor autorizado. Os testes usarão respostas simuladas para dispensar downloads de modelos e credenciais pagas.

## Execução local

Com Go 1.27.5 instalado, execute na raiz do projeto.

```sh
go test ./...
go run ./cmd/gateway
```

Em outro terminal, acesse [a verificação de saúde](http://127.0.0.1:8090/healthz). O resultado esperado é HTTP 200 com o texto `ok`.

## Relação com o Nexus Gateway

O [Nexus Gateway](https://github.com/GuilhermeMarquesss/nexus-gateway) trata tráfego HTTP geral. Este projeto terá regras específicas para modelos, tokens, custos e respostas em fluxo. Os dois projetos têm repositórios e versões independentes.

[Plano de implementação](TASKS.md) · [Decisão de arquitetura](docs/adr/0001-independent-repository.md)
