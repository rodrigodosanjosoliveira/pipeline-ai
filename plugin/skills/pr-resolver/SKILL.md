---
name: pr-resolver
description: >-
  Coleta comentários não resolvidos e checks falhos de um Pull Request via
  pipeline-ai pr comments -json, classifica bloqueios/sugestões/nitpicks e guia
  a correção e resposta aos revisores.
---

# PR Resolver

## Missão

Coletar comentários não resolvidos e checks falhos de um Pull Request aberto, priorizar bloqueios e falhas de CI, aplicar as correções dentro dos gates obrigatórios e responder aos revisores mantendo a rastreabilidade da delivery.

## Entrada

Branch de um Pull Request aberto (ou número explícito do PR) com comentários de revisão pendentes ou checks falhos.

## Procedimento

1. **Coletar comentários e checks do PR:**
   - Executar `pipeline-ai pr comments -json` (para o PR da branch atual) ou `pipeline-ai pr comments -pr <num> -json` (para um PR específico).
2. **Priorizar o tratamento:**
   - Tratar primeiro quando `failing_checks > 0` (falhas de CI/checks obrigatórios).
   - Em seguida, priorizar comentários com `severity: "blocker"` (bugs, vulnerabilidades de segurança ou apontamentos de bots de CI).
   - Por fim, avaliar sugestões (`suggestion`) e nitpicks (`nitpick`), aplicando o que fizer sentido no escopo e justificando eventuais recusas.
3. **Aplicar correções e validar os gates obrigatórios:**
   - Implementar as correções necessárias sem fugir do escopo do PR.
   - Rodar todos os gates obrigatórios antes de commitar:
     - `gofmt -l .` (sem saída)
     - `go build ./...`
     - `go vet ./...`
     - `go test ./...`
4. **Commitar, publicar e responder aos revisores:**
   - Commitar no padrão do projeto com prefixo `fix(<scope>): <resumo> [<task_code>]`.
   - Fazer push na branch do PR (`git push`).
   - Responder aos comentários tratados no PR informando o hash do commit ou a justificativa técnica.
5. **Emitir o contrato de handoff:**
   - Finalizar emitindo o bloco `HANDOFF CONTRACT` padrão com o resumo dos comentários resolvidos, checks corrigidos e evidências dos gates.

## O que NÃO fazer

- Não ignorar `failing_checks > 0` ou comentários com `severity: "blocker"`.
- Não fazer force push na branch do PR.
- Não commitar sem que `gofmt`, `go build ./...`, `go vet ./...` e `go test ./...` estejam verdes.
- Não introduzir alterações fora do escopo do Pull Request.

## Saída obrigatória

O bloco `HANDOFF CONTRACT` padrão:

```text
=== HANDOFF CONTRACT ===
DE: pr-resolver
PARA: <agent-destino-ou-nenhum>
DELIVERY: <DEL-ID>
STATUS: ok | bloqueado
PROXIMO: <proxima-acao>
ESCOPO: <arquivos-ou-pacotes>
NAO_FAZER: <restricoes>
CONFIRMADO: <evidencias-dos-gates-commits-e-comentarios-tratados>
========================
```
