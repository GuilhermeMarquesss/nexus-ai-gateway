# 0004 — Adaptadores de chat local

Decisão da fase 2. Atualiza a restrição de destino único do ADR 0003. Cada adaptador aceita uma origem local autorizada e pode ter vários aliases. A configuração antiga permanece válida.

O gateway monta uma tabela de aliases ao iniciar. Cada entrada associa um modelo a uma implementação da interface provider. O contrato recebe contexto, nome interno e mensagens em ordem. Retorna uma mensagem e o motivo de término ou um erro. O handler mantém o alias público, gera os metadados da resposta e traduz falhas em erros fixos.

Os adaptadores compartilham o transporte e o corpo de saída porque ambos recebem model, messages e stream falso. O adaptador nativo verifica done e traduz done_reason. O compatível exige uma conclusão textual com uma única escolha de índice zero. Identificadores, diagnósticos e demais campos externos são descartados.

A configuração rejeita aliases ambíguos. Um erro termina a chamada sem enviar a conversa a outro destino. O cliente não escolhe URLs. Cabe ao operador controlar os serviços locais e garantir que não encaminhem dados para terceiros.

O Compose usa as duas APIs do Ollama para evitar um segundo download. Os testes simulam servidores HTTP distintos e verificam isolamento de destinos, ordem das mensagens, redirecionamentos e erros. A compatibilidade com outras implementações depende do subconjunto documentado.
