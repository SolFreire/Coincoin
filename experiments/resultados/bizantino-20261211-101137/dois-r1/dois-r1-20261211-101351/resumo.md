# Experimento: dois-r1

- Início: 2026-12-11T10:13:51-03:00 (unix ms 1796994831093; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 749 | 749 | 0 | 0 | 0 | 12.48 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 106ms | 2.12s | 5.142s |

## Vivacidade

- Blocos durante o experimento: 194
- Maior tempo sem bloco novo durante a carga: 5.25s (a partir de 26.001s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 195 alturas, 585 comparações |
| Sem duplicação | ok | 753 transações distintas |
| Confirmadas estão na cadeia | ok | 749 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
