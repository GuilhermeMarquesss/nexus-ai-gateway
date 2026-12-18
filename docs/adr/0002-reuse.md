# 0002 — Reaproveitamento do Nexus Gateway

Origem: [Nexus Gateway, ecf574c](https://github.com/GuilhermeMarquesss/nexus-gateway/tree/ecf574c). O aviso da licença MIT está preservado em LICENSE. O módulo compila sem acesso ao repositório de origem.

## Componentes presentes

- `cmd/gateway` adapta os dois listeners, cancelamento por sinal e encerramento gracioso. O teste de drenagem verifica uma requisição real durante o encerramento. Mantivemos /healthz público na porta 8090 para compatibilidade com a base inicial. A administração usa 8091.
- `internal/httpx` extrai a geração de X-Request-ID e o registro de status e duração. Um teste verifica a exclusão de dados sensíveis. Evite registrar corpos, chaves e URLs também nos futuros adaptadores.
- `internal/auth` preserva a validação de X-API-Key com SHA-256 e comparação em tempo constante. Ganhou testes próprios. Na etapa 4, definir o contrato de Authorization Bearer, a identidade do cliente e a separação das credenciais do provedor.
- `internal/breaker` preserva a máquina de estados e testes com tempo simulado. Na etapa 5, definir quais falhas de inferência afetam cada destino. Os pacotes auth e breaker ainda não participam do fluxo HTTP.

## Decisões para as próximas etapas

1. Reaproveitar o padrão de validação estrita de YAML. O novo esquema deve relacionar aliases a modelos e destinos permitidos. Construir requisições de saída explicitamente, com cancelamento e limites de tamanho. Não aceitar destinos arbitrários enviados pelo cliente.
2. Não transportar o proxy genérico nem repetir automaticamente POSTs. Uma inferência pode gerar custo mesmo após cancelamento ou perda da resposta. Para SSE, testar o envio incremental e a desconexão.
3. A cota original cobra por requisição. O orçamento de IA precisa reservar e reconciliar uso de tokens. Adiar Redis até o desenho desse contrato.
4. Adaptar métricas e painéis depois de definir os indicadores de inferência. Os resultados do k6 do projeto HTTP não medem geração de texto.

Nenhum histórico Git, arquivo .env, diretório vendor, volume ou dado de benchmark foi transferido.
