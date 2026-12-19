# Administração e orçamento

[Início](../README.md) · [Execução local](setup.md) · [API](api.md) · [Administração](administration.md) · [Configuração](models.md) · [Operação](operations.md)

O painel controla a autorização de novas chamadas. O consumo de tokens fica em memória e as políticas persistem no diário local.

## Painel administrativo

Abra o [painel local](http://127.0.0.1:8091/admin/) e cole a chave de `.nexus/admin.secret`. Se você já tem a chave de inferência e ainda precisa gerar a administrativa, execute `go run ./cmd/keygen -admin` antes de reconstruir o gateway. No PowerShell, copie o segredo sem imprimi-lo no terminal.

```powershell
Get-Content -Raw .nexus/admin.secret | Set-Clipboard
```

Depois de entrar, limpe a área de transferência e mantenha o arquivo privado. A chave de inferência não abre o painel. Use **Sair** ao terminar.

- **Clientes** permite suspender chaves, editar o limite e escolher os aliases permitidos. O mínimo é 4.608 tokens. Desmarcar todos impede novas inferências. A redução de limite conserva consumo e reservas.
- **Modelos** permite ativar ou suspender aliases do YAML, inclusive como destino alternativo. As chamadas em andamento continuam. Um cliente sem política explícita pode utilizar todos os aliases ativos.
- **Auditoria** mostra as 100 alterações mais recentes. Antes de salvar, confira os campos do cartão. Salvar ou atualizar recarrega os dados de todos os cartões.

A API em `http://127.0.0.1:8091/admin/api` exige Bearer administrativo. Use `GET` para ler a revisão, clientes, modelos e auditoria. Use `PUT` com JSON e a revisão lida para salvar um item. Exemplos de corpos independentes para a revisão inicial:

```json
{"revision":0,"kind":"client","id":"local","enabled":true,"aliases":["local"],"limit_tokens":50000}
```

```json
{"revision":0,"kind":"model","id":"local-compat","enabled":false}
```

Uma edição desatualizada retorna 409. Atualize o painel e revise a mudança. A API retorna 503 se não conseguir gravar o diário. As políticas e a auditoria persistem em `policies` no Compose e em `.nexus/state/audit.jsonl` na execução nativa. O histórico precisa dos IDs e aliases originais para ser reaplicado. Suspenda itens pelo painel em vez de remover referências do registro. Mantenha uma única instância por diário.

## Chaves e saldo

O comando de provisionamento cria a chave privada em `.nexus/local.key` e registra apenas ID, hash SHA-256 e limite em `.nexus/clients`. Mantenha o diretório privado. O Compose monta o registro e o hash administrativo em modo leitura. O gateway recusa um registro vazio, ausente ou inválido. As sondas continuam públicas. Use HTTP apenas em ambiente local confiável.

Para adicionar um cliente, execute `go run ./cmd/keygen -id equipe -tokens 50000` e reinicie o gateway com `docker compose restart gateway`. A nova chave fica em `.nexus/equipe.key`. IDs e hashes precisam ser únicos. O limite padrão é 100.000 tokens por processo. **Reiniciar repõe todos os saldos.** Use uma única instância.

Consulte o saldo da própria chave no PowerShell usando a chave de inferência.

```powershell
$headers = @{Authorization = "Bearer $(Get-Content -Raw .nexus/local.key)"}
Invoke-RestMethod -Headers $headers -Uri http://127.0.0.1:8090/v1/usage
```

| Campo | Significado |
| --- | --- |
| `limit_tokens` | Orçamento inicial do cliente |
| `reported_tokens` | Tokens de entrada e saída confirmados pelo provedor |
| `reserved_tokens` | Reservas das chamadas em andamento |
| `unconfirmed_tokens` | Reservas retidas sem contagem final confiável, inclusive em falhas |
| `available_tokens` | Saldo para novas reservas |

Cada inferência válida exige 4.608 tokens disponíveis. O gateway pede até 512 tokens de saída e usa uma janela de referência de 4.096. Configure essa janela também no servidor compatível. Uma entrada longa pode ser truncada pelo provedor ou custar mais que a reserva. O gateway desconta o total informado, libera a diferença quando houver e bloqueia novas inferências se o saldo ficar abaixo da reserva. A cota é local, em tokens, sem conversão monetária.
