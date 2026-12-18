# 0003 — Chat local sem streaming

Status aceito para a fase 1.

O servidor existente cria o handler de chat antes de abrir as portas. Uma configuração inválida impede a inicialização. O middleware existente gera o identificador e registra apenas metadados. Autenticação e circuito continuam isolados conforme o ADR 0002.

O pacote internal/chat resolve aliases de um mapa carregado na inicialização. Um único destino por processo atende todos os aliases. A lista fechada de origens atende loopback e DNS do Compose. A rede e a configuração são administradas pelo operador. O Compose desativa a nuvem do Ollama. Para execução nativa, o operador também deve usar modelos locais e desativar recursos de nuvem.

O adaptador constrói um novo POST para /api/chat com modelo, mensagens e stream falso. Não repassa cabeçalhos do cliente, não segue redirecionamentos e ignora proxies do ambiente. Uma tentativa evita duplicar inferências de resultado incerto. A desconexão ou o fim do prazo cancela a chamada HTTP. O provedor controla quando libera os recursos de inferência.

O limite de 1 MiB de entrada e 4 MiB de resposta permite validar cada documento inteiro antes de responder. São limites por requisição. A memória total depende da concorrência. O prazo padrão de dois minutos acomoda a carga inicial do modelo e pode ser ajustado. A drenagem de dez segundos pode interromper inferências longas.

Erros externos são convertidos em mensagens fixas. O teste de integração usa um servidor HTTP efêmero para verificar tradução, privacidade, cancelamento e quantidade de chamadas. A CI dispensa downloads de modelos. O teste manual com Compose valida a rede, o modelo instalado e a tradução real.
