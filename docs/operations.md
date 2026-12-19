# Operação e testes

[Início](../README.md) · [Execução local](setup.md) · [API](api.md) · [Administração](administration.md) · [Configuração](models.md) · [Operação](operations.md)

O Compose básico executa o gateway e o Ollama. A configuração complementar ativa a coleta de métricas, o dashboard e a exportação de traces.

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

Veja o [benchmark reproduzível e os dados brutos](../observability/README.md). Para desligar apenas os serviços de diagnóstico, use `docker compose -f compose.yaml -f compose.observability.yaml stop prometheus grafana jaeger` e recrie o gateway com `docker compose up -d --no-deps gateway` para desabilitar a exportação OTLP. A recriação repõe os saldos em memória.

## Saúde, encerramento e testes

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
