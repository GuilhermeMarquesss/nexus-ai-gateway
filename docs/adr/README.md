# Decisões de arquitetura

[Voltar ao projeto](../../README.md)

Cada registro descreve a decisão tomada naquele momento. Para entender como o gateway lida com uma falha durante o streaming, leia os registros 0005, 0006 e 0007 em sequência.

| Registro | Pergunta de engenharia |
| --- | --- |
| [0001 · Repositório independente](0001-independent-repository.md) | Por que separar o gateway de IA do projeto HTTP original? |
| [0002 · Reaproveitamento](0002-reuse.md) | Quais componentes do Nexus Gateway podem ser usados em inferências? |
| [0003 · Chat local](0003-local-chat.md) | Como limitar os destinos e o tamanho das respostas? |
| [0004 · Adaptadores](0004-providers.md) | Como trocar de protocolo sem mudar o contrato público? |
| [0005 · Streaming](0005-streaming.md) | Como transmitir uma resposta parcial e detectar uma interrupção? |
| [0006 · Orçamento](0006-client-budgets.md) | O que acontece com a reserva quando o provedor não confirma o consumo? |
| [0007 · Roteamento](0007-routing.md) | Quando é seguro usar um modelo alternativo? |
| [0008 · Administração](0008-administration.md) | Como evitar edições conflitantes e recuperar as permissões após um reinício? |
| [0009 · Observabilidade](0009-observability.md) | Como medir a inferência sem registrar o conteúdo das conversas? |
