# Experimentos de falha (fase 8)

Cada experimento roda o `coincoin-exp` contra a rede enquanto uma falha é injetada por fora
(queda, partição, atraso, nó bizantino). A ferramenta não injeta falhas: só gera carga, mede
e confere.

## Como rodar

Com a rede no ar e **nova** (gênese padrão, sem outras transações), de dentro de `node/`:

```
go run ./cmd/coincoin-exp -label base -duration 30s
```

Os resultados vão para `experiments/resultados/<label>-<data>/`:

- `txs.csv`: uma linha por transação: worker, hash, nonce, quando foi enviada e concluída
  (ms desde o início da carga), latência, resultado, altura, tentativas e o nó que respondeu.
- `alturas.csv`: o `/health` de cada nó a cada 250 ms (`-sample`).
- `resumo.md`: contagens, latência p50/p95/máxima, maior tempo sem bloco e a conferência.

A saída é 0 se os invariantes valem, 1 se algum foi violado e 2 se o experimento não rodou.
Com `-summary arquivo.csv`, cada rodada acrescenta uma linha com seus números a esse CSV.

## Experimentos

| Script | Fase | O que faz |
|---|---|---|
| `linha-de-base.sh` | 8b | Rede saudável no Docker, 1 a 16 workers, 3 repetições; cada rodada numa rede nova (`down -v`) |
| `quedas.sh` | 8c | 4 workers por 60 s; cenário `um` (n3 cai e volta) e `dois` (n3 e n4 caem, voltam um de cada vez); 3 repetições; guarda `eventos.csv` e `nos.log.gz` (leia com `zgrep`) |
| `particoes.sh` | 8d | `iptables DROP` entre grupos dos 10 s aos 30 s: `meio` ({n1,n2} \| {n3,n4}) e `isolado` ({n1,n2,n3} \| {n4}); 3 repetições |
| `rede-lenta.sh` | 8e | `tc netem` só no tráfego entre nós dos 10 s aos 40 s: `atraso` (100 ± 20 ms), `perda` (10%), `extremo` (2,5 s, acima do `TimeoutPropose`) e `lento` (2,5 s só no n4); 3 repetições |
| `bizantino.sh` | 8f | Validador bizantino a rodada inteira (`BIZANTINO_N4=…` no `docker-compose.yml`): `calado` (n4 silent), `equivoca` (n4 equivocate) e `dois` (n3 e n4 equivocate, além de f); 3 repetições |

O comum dos scripts de falha (rede nova, injeção no tempo certo, logs, `eventos.csv`) fica em `lib.sh`.
Rode os lotes com o Mac na tomada e a tampa aberta: o `lib.sh` impede o sono por inatividade
(`caffeinate`), mas não o de tampa fechada.

`python3 experiments/janela.py experiments/resultados/<lote>` calcula as métricas da janela de
falha de cada rodada (vazão antes, durante e depois, latência, eventos de consenso e do detector
nos logs) e grava `<lote>/janela.csv`.

## Resultados

Relatório da fase 8 (LaTeX): `docs/relatorio-fase8/`; metodologia no ADR 0022. Para refazer a
tabela e as figuras:
`python3 experiments/consolidar.py` (gera `resultados/consolidado.csv` e `resultados/resumo.csv`)
e `experiments/.venv/bin/python experiments/graficos.py` (crie o venv com
`python3 -m venv experiments/.venv && experiments/.venv/bin/pip install -r experiments/requirements.txt`).

- 8b, linha de base: `resultados/linha-de-base-20261210-162222/analise.md`. Até 16 workers a
  vazão cresce linear (≈ 12 confirmadas/s por worker, 188/s com 16) e a latência fica em
  ~90 ms (p95 ~110 ms), dominada pelo `IdleCheckInterval` de 100 ms; invariantes ok nas 15 rodadas.
- 8c, quedas: `resultados/quedas-20261210-164114/analise.md`. Com 1 nó fora a cadeia anda com
  paradas de ~3,1 s a cada 4 alturas (proponente morto); com 2 fora ela para sem divergir e
  volta ~5,7 s depois do quórum voltar (reconexão + sincronização); invariantes ok nas 6 rodadas.
- 8d, partições: `resultados/particoes-20261211-062825/analise.md`. No 2×2 a cadeia para sem
  divergir e volta 3–4 s depois do heal; no 3×1 a maioria segue, mas o n4 isolado responde
  `pending` e `/health ok` com dados velhos, e quem fala com ele espera 20–23 s; invariantes ok
  nas 6 rodadas.
- 8e, rede lenta: `resultados/rede-lenta-20261211-074452/analise.md`. Com 100 ms entre nós a
  vazão cai a 5,3/s (lei de Little: 4 workers ÷ 0,75 s); 10% de perda custa só ~21% (o TCP
  troca perda por atraso); com 2,5 s, acima do `TimeoutPropose`, sai 1 bloco em 29 s até os
  prazos crescerem (sincronia parcial); um validador lento (3,8/s) é pior que um morto (4,5/s);
  invariantes ok nas 13 rodadas (`lento-r3` descartada: o Mac dormiu).
- 8f, bizantinos: `resultados/bizantino-20261211-101137/analise.md`. Um n4 calado custa o mesmo
  que um morto (4,6/s); um n4 equivocador (f = 1) deixa 530–800 provas assinadas e não quebra
  nada (27–36/s); dois equivocadores (f + 1) derrubam a vazão para 12–19/s sem divergir, porque o
  ataque não é coordenado: a garantia acaba, mas não foi explorada; invariantes ok nas 9 rodadas.

## O que é medido

- **Carga em laço fechado:** cada worker tem a própria conta (semente
  `coincoin/exp/remetente/<i>`, abastecida pela torneira) e só envia a próxima transferência
  depois que a anterior confirma. Mais workers = mais carga.
- **Latência de confirmação:** do primeiro envio até `GET /tx/{hash}` responder `confirmed`.
  A resolução é o `-poll` (padrão 100 ms): valores abaixo disso não são medidos.
- **Failover do cliente:** erro de rede passa para o próximo nó; 404 faz reenviar os mesmos
  bytes (envio idempotente). O worker fica no nó que funcionou.

## O que é conferido no fim

Depois que os nós no ar param na mesma altura (até 30 s), a ferramenta lê de cada um a cadeia
inteira e os saldos das contas do experimento.

| Verificação | Tipo | Falhou quer dizer |
|---|---|---|
| Acordo | invariante | dois nós honestos com blocos diferentes na mesma altura |
| Sem duplicação | invariante | uma transação aplicada duas vezes |
| Confirmadas estão na cadeia | invariante | o nó disse `confirmed` e o bloco não a tem |
| Conservação dos saldos | invariante | CC criado ou destruído |
| Coleta | aviso | algum nó fora do ar no fim ou alturas diferentes: conferido só o que deu |

A conservação soma só a torneira e as contas do experimento; por isso a rede precisa ser nova.
