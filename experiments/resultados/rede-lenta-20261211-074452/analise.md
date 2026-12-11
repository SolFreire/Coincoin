# 8e — Rede lenta e com perda

## Método

- Data: 2026-12-11. macOS 26.6.2, Apple M5, OrbStack (Docker 29.8.2, kernel Linux 7.2.12),
  imagem `alpine:3.22` com `iproute2-tc`. 4 nós, `coincoin-exp` com 4 workers em laço fechado
  por 60 s, `-poll 20ms`, `-drain 40s`. 4 cenários × 3 repetições + 1 reposição; cada rodada
  numa rede nova (`docker compose down -v`).
- Falha = `tc netem` na saída (egress) de cada nó afetado, dos ~10 s aos ~40 s. Uma fila `prio`
  com uma quarta faixa passa pelo netem, e filtros `u32` mandam para ela **só** os pacotes
  destinados aos IPs dos outros nós. O cliente, no host, não sofre a falha (conferido antes do
  lote: n1→n2 com 300 ms, host→n1 com 4 ms). Aplicar leva 0,4–1,0 s (`levou_ms`).
- Métricas de janela por `experiments/janela.py` (gravadas em `janela.csv`): a janela vai do fim
  da aplicação da falha ao início da remoção; blocos e confirmadas/s antes, durante e depois; a
  latência é a das transações **enviadas** dentro da janela; os eventos de log são contados da
  injeção até 1 s depois da remoção.

| Cenário | Nós afetados | netem | O que testa |
|---|---|---|---|
| `atraso` | todos | `delay 100ms 20ms distribution normal` | rede de longa distância |
| `perda` | todos | `loss 10%` | omissão de mensagens |
| `extremo` | todos | `delay 2500ms` | atraso maior que o `TimeoutPropose` (2 s) |
| `lento` | só o n4 | `delay 2500ms` | um validador lento, os outros três rápidos |

## Resultados

Invariantes ok nas 13 rodadas (52 verificações). Nenhuma transação falhou nem ficou sem
confirmação. Médias das 3 rodadas válidas de cada cenário (por rodada em `janela.csv`):

| Cenário | Confirmadas/s antes | na janela | depois | Blocos na janela (~29 s) | p50 na janela | p95 na janela | Máxima na janela | 1º bloco após remover |
|---|---|---|---|---|---|---|---|---|
| `atraso` | 50,5 | **5,3** | 50,7 | 75–80 | 726–780 ms | 814–856 ms | 856–887 ms | 0,25–0,27 s |
| `perda` | 55,8 | **43,9** | 53,6 | 297–380 | 86–90 ms | 191–201 ms | 1,0–2,0 s | 0,05–0,25 s |
| `extremo` | 57,5 | **0,1** | 54,3 | **1** | — | — | 5,0–22,6 s | 1,0–2,1 s |
| `lento` | 50,8 | **3,8** | 46,6 | 34–36 | 68–110 ms | 3,3–3,4 s | 3,3–5,1 s | 0,3–1,1 s |

Para comparar, a queda de um validador no 8c medida com a mesma régua (`janela.py` sobre
`quedas-20261210-164114`, cenário `um`): 4,5 confirmadas/s e 29–31 blocos na janela.

Eventos nos logs dos 4 nós durante a janela:

| Cenário | Prazo da proposta esgotado | Nova rodada | Suspeitas (todas falsas) | Desconexões |
|---|---|---|---|---|
| `atraso` | 0 | 0 | 0 | 0 |
| `perda` | 0 | 0 | 0 | 0 |
| `extremo` | 7–9 | 8 | 5–8 | 0 |
| `lento` | 27–28 | 32–36 | 0 | 0 |

## Interpretação

**`atraso` — a latência vira o gargalo, e a vazão segue a lei de Little.** Com 100 ms por
sentido, nenhuma rodada extra foi necessária: o consenso só ficou mais lento. Uma transação leva
~750 ms, cerca de 7 atrasos de um sentido: chegar ao proponente pelo gossip, esperar a altura em
andamento terminar, e as três fases (proposta, prevote, precommit). Como a carga é em laço fechado
(cada worker espera a confirmação antes de enviar a próxima), vazão = workers ÷ latência =
4 ÷ 0,75 s ≈ 5,3/s, exatamente o medido. O sistema não está saturado; está esperando a rede.

**`perda` — o TCP transforma omissão em atraso.** Com 10% dos pacotes descartados, a vazão caiu
só ~21% e a mediana não mudou. O p95 dobrou e a máxima foi a 1–2 s, que são os tempos de
retransmissão do TCP. O consenso não viu mensagem perdida nenhuma (zero rodadas extras), porque a
camada p2p usa TCP: o canal confiável esconde a perda e cobra em latência. É a abstração de
"canal confiável sobre rede não confiável" funcionando.

**`extremo` — sincronia parcial: sem prazo maior que o atraso, não há decisão.** Com 2,5 s por
sentido, maior que o `TimeoutPropose` de 2 s, saiu **um** bloco em ~29 s em cada rodada. Traço da
altura 160 no `extremo-r2` (logs do n1 e do n2):

- rodada 0 (prazo 2,0 s): a proposta chega depois do prazo; os nós votam nil;
- rodada 1 (prazo 2,5 s): de novo não dá; cada rodada fracassada custa 8–11 s, porque também os
  votos que encerram a rodada levam 2,5 s para chegar;
- rodada 2 (prazo 3,0 s): o prazo finalmente cobre o atraso, e a decisão sai em 7,5 s
  (3 × 2,5 s: proposta, prevote e precommit).

Os prazos crescem `Delta` = 500 ms por rodada justamente para isso: na sincronia parcial (Dwork,
Lynch e Stockmeyer, 1988) existe um limite de atraso desconhecido, e o algoritmo só garante
vivacidade quando os prazos o ultrapassam. A segurança não depende de prazo nenhum: nenhuma
divergência. Depois de remover o atraso, o primeiro bloco veio em 1–2 s.

O detector de falhas suspeitou de 5 a 8 pares no instante em que o atraso começou (silêncio de
3,0–3,4 s > `SuspectAfter` de 3 s: os 2,5 s do atraso somados a até 1 s do intervalo de
heartbeat) e desistiu de todas as suspeitas em menos de 2 s. Com o atraso constante, os
heartbeats voltam a chegar a cada 1 s, só que deslocados. É a detecção de falhas não confiável
em ação: um atraso grande é indistinguível de uma queda até a próxima mensagem chegar.

**`lento` — um validador lento é um pouco pior que um morto.** Os outros três formam quórum
sem o n4, então 3 de cada 4 alturas saem em ~100 ms (p50 de 68–110 ms). Na altura em que o n4 é
o proponente, a proposta chega 2,5 s depois do prazo de 2 s e todos esperam o prazo esgotar e
uma rodada nova (p95 de 3,3–3,4 s). Foram 3,8 confirmadas/s na janela contra 4,5 com o validador
morto no 8c. Lento é pior porque o morto é detectado pelo fechamento da conexão TCP, e o lento
continua "conectado" e sem suspeita nenhuma (zero suspeitas): ninguém deixa de esperar por ele.
É o mesmo padrão do n4 isolado do 8d, visto agora do lado do consenso.

## Incidente: `lento-r3` está fora do protocolo

A tampa do Mac foi fechada durante o lote. O `pmset -g log` registra o sono do sistema às
07:56:34, 16 s depois do início do `lento-r3`. O resultado:
- a remoção do atraso, que devia ocorrer aos 40 s, ocorreu aos 81 s (o laço de espera do script
  parou junto com o Mac);
- os logs mostram que o atraso deixou de valer por volta dos 17 s, com o n4 propondo e decidindo
  em tempo normal.

A rodada fica guardada como foi (`lento-r3/`, linha em `rodadas.csv` e `janela.csv`) mas **não
entra nas médias**. Ela foi reposta pelo `lento-r4` (`PRIMEIRA=4`), rodado com `caffeinate` e
com resultado igual ao das outras rodadas válidas.

As rodadas `lento-r1`, `atraso-r2` e `perda-r2` rodaram com a tela apagada, mas sem o sistema
dormir. Seus eventos ocorreram na hora planejada (remoção aos 39,2–40,1 s) e os números
coincidem com os das outras repetições; foram mantidas. A partir deste lote, o `lib.sh` mantém o
Mac acordado com `caffeinate` e grava em `eventos.csv` o atraso de cada evento em relação ao
plano (`atrasou_ms`). O `lento-r4`, o único rodado com essa coluna, teve 84 ms.

## Limitações

- O netem atrasa só a saída de cada nó. No `lento`, só o que o n4 envia atrasa; o que ele recebe
  chega em dia. Um atraso de ida e volta pediria netem também na entrada (`ifb`).
- 3 repetições por cenário: os números servem para comparar ordens de grandeza, não para
  intervalos de confiança.
- O cliente nunca sofre a falha; a latência medida é a do consenso.
- Tudo roda numa máquina só: o "atraso" é emulado pelo kernel da VM, sem a variação de uma rede
  real além do `20ms distribution normal` do `atraso`.

## Sugestões (não implementadas)

- `TimeoutPropose` adaptativo (por exemplo, a partir do tempo das últimas alturas): no
  `extremo`, começar a altura com um prazo já grande economizaria as duas rodadas perdidas.
- Pular o proponente que esgotou o prazo nas últimas alturas, ou reduzir o prazo para ele, para
  amenizar o `lento`. Muda a regra de rotação, então pede ADR.
