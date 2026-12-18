# 0007 — Seleção de destino antes da inferência

A fase 5 reutiliza internal/breaker. Cada adaptador tem uma única origem configurada. Os aliases do mesmo modelo nesse adaptador compartilham o circuito. Uma falha na tradução de um protocolo não bloqueia o outro. Os estados são locais ao processo.

O operador autoriza cada par de aliases em fallbacks. A ausência de um par proíbe desvio. Não há autorização transitiva. A configuração rejeita destinos desconhecidos, cadeias, ciclos e pares que apontem para o mesmo circuito. O operador deve verificar a equivalência dos modelos e as condições de privacidade antes de autorizar o destino. A política vale para todos os clientes da instância.

Após validar a chamada, o gateway tenta adquirir o circuito primário. Somente se a aquisição for recusada ele consulta o circuito alternativo autorizado. Sem destino, responde 503 e não reserva tokens. Se faltar saldo, libera a aquisição com resultado neutro e responde 429. A solicitação admitida usa uma única reserva, uma única tentativa e o alias público original.

Falhas de transporte, respostas inválidas, truncamento, prazo de inferência esgotado, HTTP 408, 429 e 5xx contam como falhas. Demais 4xx, cancelamento pelo cliente e erros ao escrever para ele são neutros. Sucesso zera o contador. Após três falhas o circuito fica aberto por dez segundos. A primeira chamada elegível testa o destino. As demais seguem a política de indisponibilidade até o fim desse teste.

O gateway não consegue garantir se uma inferência foi executada quando a conexão falha. Mesmo antes do primeiro byte de resposta, uma repetição poderia duplicar custo ou transmitir a conversa a outro provedor. Portanto uma falha só influencia requisições futuras. A regra vale também para SSE. As retenções sem contagem final seguem o ADR 0006.

A configuração de teste em internal/chat/testdata/fallback.yaml usa loopback dentro do contêiner para simular indisponibilidade da API nativa e o serviço ollama para validar a alternativa. Os testes automatizados simulam duas origens sem acessar serviços externos.
