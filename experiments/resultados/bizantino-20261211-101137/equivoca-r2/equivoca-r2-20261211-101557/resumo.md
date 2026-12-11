# Experimento: equivoca-r2

- Início: 2026-12-11T10:15:57-03:00 (unix ms 1796994957037; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1632 | 1632 | 0 | 0 | 0 | 27.20 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 91ms | 119ms | 2.127s |

## Vivacidade

- Blocos durante o experimento: 421
- Maior tempo sem bloco novo durante a carga: 2.251s (a partir de 9.75s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 422 alturas, 1266 comparações |
| Sem duplicação | ok | 1636 transações distintas |
| Confirmadas estão na cadeia | ok | 1632 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
