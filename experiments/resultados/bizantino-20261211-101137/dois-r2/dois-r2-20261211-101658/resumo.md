# Experimento: dois-r2

- Início: 2026-12-11T10:16:58-03:00 (unix ms 1796995018737; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 1156 | 1156 | 0 | 0 | 0 | 19.27 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 74ms | 2.077s | 2.129s |

## Vivacidade

- Blocos durante o experimento: 305
- Maior tempo sem bloco novo durante a carga: 2.251s (a partir de 27.5s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 307 alturas, 921 comparações |
| Sem duplicação | ok | 1160 transações distintas |
| Confirmadas estão na cadeia | ok | 1156 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
