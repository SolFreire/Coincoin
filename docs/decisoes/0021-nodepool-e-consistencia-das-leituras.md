# 0021 — NodePool do app e consistência das leituras

- Status: aceita
- Data: 2026-12-10

## Contexto e problema
O app fala com 4 nós (`COINCOIN_NODES`), e qualquer um pode estar fora do ar, atrasado
(sincronizando) ou mentindo (até f = 1). O app é cliente leve: não guarda a cadeia nem
confere blocos. Se ele escolher um nó qualquer a cada pedido, o saldo pode "voltar no
tempo" entre duas telas, um nó que mente a altura pode atrair o app, e um envio pode ser
repetido ou dado como perdido sem ter sido. Como escolher de qual nó ler e para qual enviar?

## Critérios de decisão
- Leituras não voltam no tempo dentro da mesma sessão do app.
- Um nó sozinho não decide para onde o app vai.
- Nó fora do ar não interrompe o uso enquanto houver outro em dia.
- Nunca concluir "não foi enviado" sem certeza (o envio é idempotente pelo hash).
- Simples o bastante para o app (UIKit, sem cadeia local).

## Opções consideradas
- **NodePool: um nó por vez, escolhido por altura de referência, com failover**
- Nó fixo configurado
- Nó aleatório (ou rodízio) a cada pedido
- Leitura com quórum: perguntar a f + 1 nós e aceitar só respostas iguais
- Cliente leve verificável: cabeçalhos com certificado de commit e provas Merkle do estado

## Decisão
**NodePool** (`app/Coincoin/Services/NodePool.swift`), um `actor` que também é `NodeClient`.

- **Saúde:** `health` de todos em paralelo a cada 5 s (`monitor`).
- **Altura de referência:** a (f + 1)-ésima maior altura informada. Pelo menos um nó honesto
  chegou lá, então um nó que infla a própria altura não muda a referência.
- **Escolha e permanência:** o mais rápido entre os que estão na referência; o app **fica
  com ele** enquanto continuar em dia.
- **Failover** em `.unreachable`, `.timedOut`, `.invalidResponse` e `SYNCING`, nesta ordem:
  em dia (por latência), atrasados, sincronizando, fora do ar. Recusas do protocolo
  (`INVALID_NONCE`…) não trocam de nó.
- **Combinação de erros:** se algum nó tentado pode ter recebido o pedido (prazo esgotado,
  resposta inválida), o erro final é de resultado desconhecido, e o `TransactionTracker`
  consulta o hash antes de reenviar.
- **Atualização:** a Carteira consulta o pool a cada 5 s enquanto está visível (polling; o
  contrato não tem push).

### Consequências
- Positivas: queda de um nó vira troca no indicador; visto com `kill -9` no nó atual, antes
  e depois do consenso (ADR 0020).
- Positivas: leituras monotônicas na prática: o app só troca de nó quando o atual cai ou
  atrasa, e o novo está na referência.
- Negativas: **o app confia no conteúdo da resposta de um único nó.** No teste com n4
  bizantino, o app lia justamente do n4; deu certo porque o modo `equivocate` só mente no
  consenso. Um nó que mentisse também na API mostraria saldo e histórico falsos.
- Negativas: a monotonicidade não é garantida após uma troca: o nó novo pode estar um bloco
  atrás do anterior dentro da janela de 5 s.
- Negativas: polling custa cerca de 8 pedidos a cada 5 s (pool + Carteira) por aparelho.

## Prós e contras das opções
### NodePool
- Bom, porque tolera queda e atraso sem custo extra por leitura.
- Ruim, porque não tolera um nó que mente no conteúdo.
### Nó fixo
- Ruim, porque a queda dele derruba o app.
### Aleatório a cada pedido
- Ruim, porque nós em alturas diferentes fazem o saldo ir e voltar.
### Leitura com quórum (f + 1 iguais)
- Bom, porque f + 1 respostas iguais incluem pelo menos uma honesta.
- Ruim, porque multiplica pedidos e exige comparar respostas de alturas diferentes. Fica
  como próximo passo para saldo e status de transação.
### Cliente leve verificável
- Bom, porque confia só na matemática: o certificado de commit (2f + 1 assinaturas) prova o
  cabeçalho e a prova Merkle prova o saldo.
- Ruim, porque exige raiz de estado no bloco e provas no contrato, mudanças grandes no nó.

## Conceito de Sistemas Distribuídos
**Garantias de sessão** (leituras monotônicas) e **tolerância a falhas do lado do cliente**:
o pool trata réplicas fora do ar e atrasadas, e usa a regra f + 1 para não ser enganado na
altura. A **confiança no conteúdo** é o limite: replicação tolera mentirosos no consenso,
mas um cliente que lê de uma réplica só herda a honestidade dela. Fechar essa brecha pede
quórum de leitura ou provas verificáveis.
