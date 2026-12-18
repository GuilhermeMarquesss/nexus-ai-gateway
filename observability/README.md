# Benchmark local de chat SSE

Medições de 18/12/2026 no Windows com Docker Desktop, Ryzen 5 5500, 12 threads lógicas e limite de 7,7 GiB no Docker. Ollama 0.40.16 em CPU, Qwen2.5 0.5B (ID a8b0c5157701), cliente Go 1.27.5. Prometheus, Grafana e Jaeger estavam ligados.

## Reprodução

Conclua a primeira execução do [README](../README.md) e mantenha a configuração padrão do alias local-compat. Na raiz do projeto, execute:

```sh
docker compose -f compose.yaml -f compose.observability.yaml up -d --build
docker compose -f compose.yaml -f compose.observability.yaml -f compose.bench.yaml run --rm --no-deps -T bench -pairs 10
```

O cliente lê somente a chave local montada em modo leitura. As chamadas pelo gateway consomem o saldo normal. O acesso direto fica na rede Docker. A saída CSV pode ser redirecionada para um novo arquivo. Se faltar a chave, ocorrer erro HTTP ou faltar o evento final, o programa termina com erro. Descarte rodadas incompletas.

Uma verificação nativa em SSE precedeu cada rodada registrada. O cliente faz um par de aquecimento excluído do CSV e dez pares medidos. Em cada par há uma chamada direta a /v1/chat/completions do Ollama e outra pelo gateway. A primeira chamada medida passa pelo gateway. A ordem se inverte a cada par. Concorrência 1, mesma mensagem fixa em cmd/bench, stream e include_usage ativos, máximo de 512 tokens de saída e sem repetição automática. Os tempos partem do início do POST e terminam no primeiro texto e no marcador [DONE], respectivamente.

## Resultados

Medianas em milissegundos de dez amostras por caminho e por rodada. Todas as 40 respostas medidas tiveram 38 tokens de saída.

| Rodada | Caminho | Primeiro texto | Total |
| --- | --- | ---: | ---: |
| [Inicialização do Grafana](benchmark.csv) | Direto | 19,514 | 547,598 |
| Inicialização do Grafana | Gateway | 20,100 | 538,334 |
| [Serviços inicializados](benchmark-stable.csv) | Direto | 18,495 | 526,262 |
| Serviços inicializados | Gateway | 19,168 | 519,999 |

Na segunda rodada a diferença entre medianas até o primeiro texto foi de +0,673 ms. A duração total variou entre 517,360 e 537,040 ms direto e entre 515,631 e 538,757 ms pelo gateway. As faixas se sobrepõem. A amostra pequena, o reaproveitamento de contexto, a ordem e a carga da máquina podem influenciar o resultado. Esses dados não demonstram ganho de velocidade na inferência nem medem capacidade sob concorrência.
