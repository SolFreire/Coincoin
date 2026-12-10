# 0016 — Produtor de blocos provisório e sincronização da cadeia

- Status: substituída pelo ADR 0020 (consenso bizantino). A sincronização descrita aqui
  continua valendo, agora exigindo certificado de commit em cada bloco.
- Data: 2026-12-09

## Contexto e problema
O ledger (ADR 0015) valida e aplica blocos, mas alguém precisa montá-los, e todos os nós
precisam aplicar os mesmos blocos na mesma ordem. O consenso bizantino só chega na fase 7.
Como produzir blocos até lá, e como um nó que ficou para trás alcança os outros?

## Critérios de decisão
- Permitir confirmar transações já, sem antecipar o consenso.
- Os nós não confiam no produtor: cada bloco é revalidado por inteiro.
- Um nó que estava fora do ar alcança a cadeia sozinho.
- Deixar explícito o que a fase 7 vai trocar.

## Opções consideradas
- **Um produtor fixo, escolhido por configuração (`-producer`, padrão `n1`)**
- Rodízio de produtor por altura, sem votação
- Esperar a fase 7 para ter blocos

## Decisão
- O produtor monta um bloco a cada 2 s, só quando há transações pendentes, aplica, tira do
  pool o que confirmou e manda o bloco aos pares (`block`).
- Quem recebe aceita só blocos cujo `producer` é o configurado; aplica se a altura é a
  seguinte, repassa aos outros pares (menos a quem mandou) e ignora o que já tem.
- Bloco com altura à frente: pede os que faltam (`getblocks {from}`); a resposta vem em
  lotes de até 50 blocos, como mensagens `block` comuns, na ordem.
- A cada 5 s cada nó anuncia o topo (`tip {height, hash}`); quem está atrás pede os blocos.
- Transações confirmadas saem do pool e não voltam a circular; as que ficaram com nonce velho
  são descartadas.
- Implementação em `node/internal/replica`; a ligação das camadas em `node/internal/service`.

### Consequências
- Positivas: transações confirmam e todos os nós chegam ao mesmo hash do topo.
- Negativas (o que a fase 7 resolve):
  - **Vivacidade:** se o produtor cair, ninguém produz blocos.
  - **Censura:** o produtor escolhe o que entra no bloco.
  - **Equivocação:** um produtor bizantino pode mandar blocos diferentes e válidos, na mesma
    altura, para nós diferentes; os honestos divergiriam sem perceber.
  - **Identidade:** o campo `producer` não é assinado; qualquer par que mande um bloco
    escrevendo `n1` passa nessa checagem (o conteúdo continua revalidado).

## Prós e contras das opções
### Produtor fixo
- Bom, porque é o mínimo para confirmar e deixa os problemas do consenso visíveis.
### Rodízio sem votação
- Ruim, porque já exige concordar sobre de quem é a vez quando um nó está fora do ar, que é
  metade do problema do consenso, sem resolver a equivocação.
### Esperar a fase 7
- Ruim, porque a API completa (fase 5) e o app (passo 10) ficariam sem transações confirmadas.

## Conceito de Sistemas Distribuídos
Replicação primário-cópia: um primário ordena as entradas e as cópias aplicam a mesma
sequência. Sincronização de quem ficou atrás (catch-up) por anúncio de topo e pedido de lotes.
Os pontos fracos registrados acima são exatamente os que um protocolo de consenso bizantino
(n = 4, f = 1, quórum 3) existe para resolver.
