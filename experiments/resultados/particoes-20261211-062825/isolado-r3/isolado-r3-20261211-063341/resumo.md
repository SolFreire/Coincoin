# Experimento: isolado-r3

- Início: 2026-12-11T06:33:41-03:00 (unix ms 1796981621166; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2796 | 2796 | 0 | 0 | 0 | 46.60 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 66ms | 93ms | 22.937s |

## Vivacidade

- Blocos durante o experimento: 711
- Maior tempo sem bloco novo durante a carga: 3.251s (a partir de 10.751s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 714 alturas, 2142 comparações |
| Sem duplicação | ok | 2800 transações distintas |
| Confirmadas estão na cadeia | ok | 2796 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
