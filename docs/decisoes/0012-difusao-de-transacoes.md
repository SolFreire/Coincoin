# 0012 — Difusão de transações entre nós (gossip)

- Status: aceita
- Data: 2026-12-09

## Contexto e problema
Uma transação chega a um nó (pelo app, na fase 5) e precisa chegar aos outros três para
entrar num bloco. A camada p2p (ADR 0011) não garante entrega e a malha pode estar
incompleta (uma ligação caída). Como espalhar a transação sem repetir para sempre e sem
espalhar lixo?

## Critérios de decisão
- Chegar a todos os nós alcançáveis, mesmo sem ligação direta com a origem.
- Terminar: cada transação circula um número finito de vezes.
- Um nó bizantino não pode usar os honestos para inundar a rede, nem impedir uma
  transação verdadeira de se espalhar.
- Memória limitada.

## Opções consideradas
- **Inundação (flooding) com deduplicação por hash e validação antes de repassar**
- Repassar a um subconjunto aleatório de pares (gossip probabilístico)
- Só a origem envia a todos (sem repasse)

## Decisão
- Mensagem `tx` com o envelope do contrato como payload.
- Ao receber: se o hash já está no pool, ignora. Senão, `chain.Verify`; se válida, guarda e
  repassa a todos os pares conectados, menos quem enviou.
- Inválidas não são guardadas nem lembradas: o hash cobre só o payload, e uma cópia com
  assinatura falsa chegando antes não pode impedir a verdadeira.
- Pool limitado a 10 000 transações; cheio, sai a mais antiga.
- Implementação em `node/internal/gossip`.

### Consequências
- Positivas: com 4 nós, cada transação gera no máximo 4 × 3 = 12 mensagens e chega a
  todos os nós alcançáveis, inclusive por caminhos indiretos.
- Positivas: o lixo morre no primeiro nó honesto; só o par que o mandou gastou banda.
- Negativas: uma transação inválida repetida é verificada de novo a cada vez (custo de CPU
  que se aceita para não deixar uma falsificação bloquear a verdadeira).
- Negativas: sem antientropia, um nó que estava desconectado no momento do repasse fica sem
  a transação. Fica para o passo G3 (troca de inventário ao reconectar).
- Negativas: a transação descartada por pool cheio some deste nó.

## Prós e contras das opções
### Inundação com deduplicação
- Bom, porque é simples e, com poucos nós, o número de mensagens é pequeno.
### Gossip probabilístico
- Bom, porque escala para milhares de nós.
- Ruim, porque com 4 nós não economiza nada e só acrescenta acaso aos testes.
### Só a origem envia
- Ruim, porque falha se a ligação entre a origem e algum nó estiver caída.

## Conceito de Sistemas Distribuídos
Difusão epidêmica: cada nó repassa o que é novo, e a deduplicação por identificador garante
término. Validar antes de repassar limita o alcance de um nó bizantino ao primeiro salto.
