# 8d — Partições de rede

- Data: 2026-12-11. Docker Desktop (macOS), 4 nós, `coincoin-exp` com 4 workers por 60 s,
  `-poll 20ms`. 2 cenários × 3 repetições, cada rodada numa rede nova.
- Partição = `iptables -j DROP` nos dois sentidos entre os grupos, dos ~10 s aos ~30 s
  (aplicar leva ~0,95 s; desfazer, ~0,5 s: coluna `levou_ms` de `eventos.csv`). Só o tráfego
  entre nós é cortado: o cliente, no host, continua falando com os quatro.
- Por rodada: `eventos.csv`, `nos.log.gz` (leia com `zgrep`) e a pasta do `coincoin-exp`.
  Tabela geral em `rodadas.csv`.

| Cenário | Grupos | Quórum (3) |
|---|---|---|
| `meio` | {n1, n2} \| {n3, n4} | nenhum lado |
| `isolado` | {n1, n2, n3} \| {n4} | a maioria |

## Resultados

| Rodada | Confirmadas/s | p95 | Máxima | Maior parada | Volta depois do heal |
|---|---|---|---|---|---|
| meio-r1 | 44,1 | 106 ms | 22,2 s | 22,0 s | 2,9 s |
| meio-r2 | 32,5 | 110 ms | 23,1 s | 23,2 s | 4,0 s |
| meio-r3 | 33,7 | 92 ms | 22,2 s | 22,2 s | 3,0 s |
| isolado-r1 | 39,4 | 108 ms | 23,0 s | 3,25 s | n4 em dia 4,0 s depois |
| isolado-r2 | 31,2 | 113 ms | 20,1 s | 3,25 s | n4 em dia 1,0 s depois |
| isolado-r3 | 46,6 | 92 ms | 22,9 s | 3,25 s | n4 em dia 3,8 s depois |

**Invariantes ok nas 6 rodadas.** Nenhuma transação falhou nem ficou sem confirmação.

No `isolado`, o n4 ficou parado na altura em que a partição o pegou (184, 129 e 190) enquanto a
maioria chegava a 206, 150 e 210, e mesmo assim respondia `/health` com `status: ok`.

## Leitura

1. **2 × 2: ninguém decide, ninguém diverge.** A cadeia para logo que o corte entra (~10,5 s)
   e só volta 3–4 s depois do heal. Nenhum lado tem 3 votos, então nenhum lado decide
   sozinho: é o sistema escolhendo **consistência** em vez de **disponibilidade** (CAP). Na
   primeira fumaça, por um bug no script, a partição durou 50 s e o resultado foi o mesmo.
2. **3 × 1: a maioria segue como se o n4 tivesse caído.** As paradas de 3,25 s são as alturas
   em que o proponente da rodada 0 é o n4 (prazo da proposta + prazo do precommit), igual ao
   cenário `um` do 8c. Para a maioria, nó isolado e nó morto são indistinguíveis.
3. **Para o cliente, o nó isolado é pior que um nó morto.** O worker 3 começa no n4. Durante a
   partição, o n4 aceitou a transferência (202), respondeu `pending` em todas as consultas e o
   `/health` dizia `ok`. Como nada falhou, o cliente não trocou de nó, e a transação ficou
   **20–23 s** esperando, até o heal levar o pool do n4 à maioria (`inv` ao reconectar). Um
   nó morto teria dado erro de conexão e failover em milissegundos. É o mesmo limite do ADR
   0021: quem lê de um nó só confia na visão dele, e um nó atrasado não sabe que está
   atrasado.
4. **Detector de falhas:** os pares marcaram o n4 como `desconectado` ~6 s depois do corte
   (`p2p.DeadAfter`). Até lá o consenso já tinha seguido: ele não espera o detector, só os
   votos. O detector serve à reconexão e aos logs, não à segurança.
5. **A volta custa 1–4 s:** reconexão (backoff de até 5 s) e, no `isolado`, a sincronização
   de ~20 blocos pelo n4, mais a antientropia que entrega o pool do n4 aos outros.

## Conceitos

- **Partição e CAP:** com a rede dividida, o lado sem quórum fica indisponível para escrita em
  vez de aceitar um histórico próprio.
- **Leitura velha (stale read):** a minoria continua respondendo, com dados de antes da
  partição.
- **Detecção de falhas não confiável:** do lado de fora, "isolado" e "caído" parecem iguais; do
  lado do cliente, não.

## Limitações

- O cliente nunca é partido junto com um grupo: num cenário real, um app do lado do n4 só
  veria o n4.
- O corte leva ~0,95 s para entrar em todos os nós; nesse meio tempo a partição é parcial.
- 3 repetições por cenário.

## O que isso sugere (não implementado)

- O `/health` poderia dizer `syncing` (ou algo como `isolated`) quando o nó perde os pares e
  não vê blocos novos há algum tempo; o `NodePool` do app já troca de nó com `SYNCING`.
- O cliente poderia desconfiar de um `pending` longo e perguntar a outro nó (o ADR 0021 deixa
  a leitura com quórum como próximo passo).
