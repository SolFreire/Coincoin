# 0015 — Formato do bloco, hash e raiz Merkle

- Status: aceita
- Data: 2026-12-09

## Contexto e problema
Com o estado definido (ADR 0014), as transações precisam ser agrupadas em blocos ordenados
que todos os nós aplicam igual. O que identifica um bloco, como ele aponta para o anterior e
como saber, sem reaplicar tudo, que as transações dele não foram trocadas?

## Critérios de decisão
- Alterar qualquer bloco antigo precisa ser detectável a partir do último.
- O hash do bloco precisa dar o mesmo resultado em Go e em qualquer outra linguagem.
- Provar que uma transação está num bloco sem enviar o bloco inteiro (cliente leve, como o app).
- Um bloco recusado não pode deixar o estado pela metade.

## Opções consideradas
- **Hash de um cabeçalho binário fixo + raiz Merkle das transações**
- Hash do JSON do bloco inteiro
- Hash da concatenação dos hashes das transações (sem árvore)

## Decisão
- Cabeçalho: altura, hash anterior, horário, produtor e raiz Merkle, em bytes fixos
  (`api/contrato.md`, seção "Bloco"). O hash do bloco é o SHA-256 desses bytes.
- Raiz Merkle com prefixo `0x00` nas folhas e `0x01` nos nós internos, sem duplicar a última
  folha quando sobra uma (difere do Bitcoin de propósito).
- Gênese: altura 0, anterior com 64 zeros, sem transações; o estado inicial fica fora do bloco.
  (Alterado pelo ADR 0019: o anterior do gênese passa a ser a impressão dos saldos iniciais.)
- Um bloco é validado inteiro numa cópia do estado (`state.Clone`) e só então substitui o
  estado. Até 1000 transações por bloco.
- Bloco e Merkle em `node/internal/chain`; cadeia + estado + recibos em `node/internal/ledger`
  (pacote novo, porque `state` já depende de `chain`).

### Consequências
- Positivas: mudar uma transação antiga muda a raiz dela, o hash do bloco, o `previous` do
  seguinte e assim por diante até o topo: basta comparar o hash do topo.
- Positivas: o app poderá conferir que uma transação está num bloco com O(log n) hashes.
- Negativas: a raiz cobre o hash da transação, que cobre só o payload; a assinatura não entra
  no hash do bloco. Duas cópias do mesmo bloco podem ter assinaturas diferentes (a variante
  maleável do ADR 0002/contrato), ambas válidas e com a mesma autorização. Inofensivo, mas
  quem compara blocos byte a byte precisa saber disso.
- Negativas: o horário é o que o produtor declarou; só se exige que não volte no tempo.

## Prós e contras das opções
### Cabeçalho binário + Merkle
- Bom, porque não depende de como cada linguagem serializa JSON.
### JSON do bloco inteiro
- Ruim, porque ordem de campos, espaços e números variam entre bibliotecas; Go e Swift
  poderiam calcular hashes diferentes para o mesmo bloco.
### Concatenação dos hashes
- Ruim, porque provar que uma transação está no bloco exige todos os hashes do bloco.

## Conceito de Sistemas Distribuídos
Cadeia de hashes como registro à prova de adulteração: cada bloco se compromete com todo o
histórico anterior. Árvore Merkle como compromisso compacto com um conjunto ordenado. Validar
numa cópia e trocar só no fim torna a aplicação do bloco atômica.
