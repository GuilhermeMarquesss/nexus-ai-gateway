# Plano de implementação

Em cada etapa, executar os testes, registrar limitações, atualizar a documentação e aguardar aprovação antes de avançar.

## Base
- [x] Criar repositório e módulo Go independentes.
- [x] Verificar servidor local e testes de saúde.
- [x] Adaptar ciclo de vida HTTP, prontidão, IDs e logs JSON do Nexus Gateway.
- [x] Trazer validação de chave e circuito com testes independentes, sem ativá-los nas rotas.

## 1. Chat local
- [x] Validar aliases e destino em YAML estrito antes de abrir as portas.
- [x] Cobrir redirecionamentos, limites, falhas do provedor e cancelamento sem repetir POSTs.
- [x] Verificar inferência local no Compose com Qwen2.5 0.5B em CPU.
- [x] Definir o subconjunto de POST /v1/chat/completions compatível com OpenAI.
- [x] Validar tamanho, mensagens, modelo e destinos permitidos.
- [x] Encaminhar chamadas sem streaming ao Ollama com prazo e cancelamento.
- [x] Testar com provedor simulado e documentar um exemplo com modelo local.
- [x] Manter prompts, respostas e credenciais fora dos logs.
- [x] Configurar Docker Compose, CI, documentação e testes de integração.

## 2. Provedores
- [x] Manter aliases antigos e rejeitar conflitos entre provedores.
- [x] Separar contratos internos dos adaptadores de cada provedor.
- [x] Testar tradução de mensagens e erros sem chamadas pagas.

## 3. Streaming e tokens
- [x] Implementar SSE com cancelamento e testes de desconexão.
- [x] Distinguir consumo informado de uso indisponível sem fabricar estimativas.
- [x] Verificar JSON e SSE com os dois adaptadores e testar fluxos interrompidos.

## 4. Identidade e orçamento
- [x] Autenticar chaves virtuais e isolar o consumo por cliente.
- [x] Reservar e reconciliar custos em tokens em chamadas concorrentes.
- [x] Expor saldo por chave e separar consumo confirmado, pendente e sem contagem final.
- [x] Validar JSON e SSE com autenticação nas duas integrações locais.

## 5. Roteamento e recuperação
- [x] Integrar o circuito por adaptador e modelo e bloquear chamadas sem destino disponível antes da reserva.
- [x] Configurar destinos alternativos autorizados por política de privacidade.
- [x] Evitar cobrança duplicada e repetição após o início da resposta.

## 6. Administração
- [x] Gerenciar modelos, permissões e orçamentos com trilha de auditoria.
- [x] Isolar credenciais administrativas e verificar permissões de fallback.
- [x] Persistir as políticas e rejeitar edições concorrentes desatualizadas.

## 7. Observabilidade
- [x] Medir primeiro texto SSE, taxa de geração nativa, erros e custos em tokens.
- [x] Validar Prometheus, Grafana e traces OpenTelemetry no Jaeger local.
- [x] Comparar acesso direto e via gateway com carga reproduzível.
