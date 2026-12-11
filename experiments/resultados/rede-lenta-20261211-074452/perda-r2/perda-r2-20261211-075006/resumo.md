# Experimento: perda-r2

- Início: 2026-12-11T07:50:06-03:00 (unix ms 1796986206341; os tempos dos CSVs contam daqui)
- Nós: http://127.0.0.1:8081, http://127.0.0.1:8082, http://127.0.0.1:8083, http://127.0.0.1:8084
- Carga: 4 workers em laço fechado, 1m0s de carga + até 40s de espera, 1 CC por transferência

## Transações

| Enviadas | Confirmadas | Falharam | Recusadas | Sem confirmação | Confirmadas/s |
|---|---|---|---|---|---|
| 2538 | 2538 | 0 | 0 | 0 | 42.30 |

## Latência de confirmação (envio → confirmada)

| p50 | p95 | máxima |
|---|---|---|
| 90ms | 114ms | 2.005s |

## Vivacidade

- Blocos durante o experimento: 656
- Maior tempo sem bloco novo durante a carga: 2s (a partir de 32.752s)

## Conferência

| Verificação | Resultado | Detalhe |
|---|---|---|
| Coleta | ok | todos os nós na mesma altura |
| Acordo (mesmo bloco em cada altura) | ok | 657 alturas, 1971 comparações |
| Sem duplicação | ok | 2542 transações distintas |
| Confirmadas estão na cadeia | ok | 2538 confirmadas conferidas |
| Conservação dos saldos | ok | soma 1000000 em 4 nós |

A conservação supõe uma rede nova (gênese padrão) em que só este experimento movimentou CC.
