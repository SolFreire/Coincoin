# 8b — Linha de base (rede saudável)

- Data: 2026-12-10. Docker Desktop (macOS, 10 CPUs), 4 nós em contêineres, API pelo
  `127.0.0.1:8081–8084` do host.
- Carga: `coincoin-exp` em laço fechado, 30 s por rodada, `-poll 20ms`, 1 CC por transferência.
- 5 níveis de carga × 3 repetições = 15 rodadas, cada uma numa rede nova (`down -v`).
- Dados: `rodadas.csv` (uma linha por rodada) e uma pasta por rodada com `txs.csv`,
  `alturas.csv` e `resumo.md`.

## Resultados (média das 3 repetições)

| Workers | Confirmadas/s | Faixa | p50 | p95 | Máxima (pior rodada) | Transações por bloco |
|---|---|---|---|---|---|---|
| 1 | 12,8 | 11,8–13,3 | 88 ms | 109 ms | 115 ms | 1,0 |
| 2 | 26,5 | 22,0–32,0 | 87 ms | 110 ms | 153 ms | 2,0 |
| 4 | 54,1 | 44,5–65,4 | 88 ms | 112 ms | 135 ms | 3,9 |
| 8 | 105,3 | 92,2–118,4 | 82 ms | 107 ms | 448 ms | 7,7 |
| 16 | 188,3 | 165,8–212,5 | 91 ms | 113 ms | 299 ms | 15,2 |

Invariantes (acordo, sem duplicação, confirmadas na cadeia, conservação): **ok nas 15 rodadas**.
Nenhuma transação falhou, foi recusada ou ficou sem confirmação. O maior tempo sem bloco foi
de ~250 ms (a resolução da amostragem) em 14 rodadas e 498 ms em uma.

## Leitura

1. **A vazão cresce linearmente com a carga, e a latência não muda.** Cada worker confirma
   ~12 transações por segundo, com 1 ou com 16 workers. A rede **não saturou** até 16
   clientes: o que limita a vazão aqui é o laço fechado, não o consenso.
2. **A latência (~90 ms) vem do `IdleCheckInterval` (100 ms), não do consenso.** Sem blocos
   vazios, um validador parado só confere se há transação pendente a cada 100 ms. Num laço
   fechado, a transação nova chega logo depois do bloco anterior e espera o próximo tique.
   As três fases do Tendermint (proposta, prevote, precommit) entre 4 contêineres ficam
   abaixo disso.
3. **Os blocos agrupam a carga.** Com ~12 blocos/s fixos, as transações por bloco ≈ número de
   workers: mais carga vira blocos maiores, não mais blocos. É o *batching* que amortiza o
   custo das rodadas de votação.
4. **Variação entre repetições de até ±20 %** (4 workers: 44–65/s). O Docker Desktop divide a
   CPU com o resto do Mac; por isso cada nível tem 3 rodadas e a tabela mostra a faixa.

## Limitações

- Todos os nós e o cliente na mesma máquina: latência de rede quase zero e CPU compartilhada.
  Os números são da implementação neste ambiente, não de uma rede real (o 8e põe atraso).
- O cliente chega pelo encaminhamento de portas do Docker Desktop, que soma alguns ms.
- O ponto de saturação não foi atingido; achá-lo pede mais workers (32, 64…).
