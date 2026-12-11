# 0022 — Metodologia dos experimentos de falha (fase 8)

- Status: aceita
- Data: 2026-12-11

## Contexto e problema
A fase 8 precisa medir segurança e vivacidade do Coincoin sob falhas e servir de base a um
relatório científico. Resultados de uma rodada só, ou de rodadas que interferem entre si, não
permitem comparar cenários nem reproduzir os números. Como medir de forma comparável,
reproduzível e honesta?

## Critérios de decisão
- Cada número do relatório vem de dados brutos guardados no repositório.
- Cenários comparáveis entre si (mesma carga, mesma régua de tempo).
- O nó sob teste é o mesmo binário de produção (falha injetada de fora).
- Rodadas independentes: o estado de uma não contamina a próxima.
- Roda numa máquina só, sem dependências no nó (ADR 0002).

## Opções consideradas
- **Carga em laço fechado + rede nova por rodada + falha injetada de fora por roteiro com tempos fixos**
- Carga aberta (taxa fixa de chegada)
- Falhas simuladas dentro do código do nó (ganchos de teste)
- Uma rede longa com várias falhas em sequência

## Decisão
**Laço fechado, rede nova, falha de fora.**

- **Carga:** `coincoin-exp`, 4 workers (1–16 na linha de base), uma conta por worker, nó
  fixo por worker com troca só em erro de conexão, envio idempotente; 60 s de carga e até
  40 s de drenagem.
- **Rodada:** `docker compose down -v` e `up` (cadeia do gênese); 3 repetições por cenário.
- **Falha:** `docker compose kill/start`, `iptables`, `tc netem` (só tráfego entre nós; o
  cliente nunca sofre a falha) e `-byzantine` na subida; roteiro em `lib.sh` com tempos
  contados do início da carga, gravado em `eventos.csv` com duração e atraso de cada evento.
- **Métricas:** latência de confirmação, vazão, altura de cada nó a cada 250 ms e a janela de
  falha (`janela.py`); invariantes conferidos no fim (acordo, sem duplicação, confirmadas na
  cadeia, conservação).
- **Validade:** rodada em que a falha não seguiu o roteiro é guardada, marcada como inválida em
  `consolidado.csv` e reposta (`PRIMEIRA=n`); o lote roda com `caffeinate`.
- **Análise:** `analise.md` por lote; `consolidar.py` e `graficos.py` (matplotlib 3.9.4 em
  `experiments/.venv`) geram a tabela e as figuras do relatório.

### Consequências
- Positivas: todo número do relatório se refaz com um comando a partir dos dados brutos.
- Positivas: a vazão em laço fechado se explica pela latência (lei de Little), o que torna os
  cenários comparáveis.
- Negativas: o laço fechado não revela filas nem saturação; 3 repetições não dão intervalos de
  confiança.
- Negativas: tudo numa máquina; atraso e perda são emulados; os resultados ficam no
  repositório (~27 MB com logs gzipados).

## Prós e contras das opções
### Laço fechado, rede nova, falha de fora
- Bom, porque testa o binário real e isola as rodadas.
- Ruim, porque cada rodada custa ~2,5 min e a carga não satura o sistema.
### Carga aberta
- Bom, porque mostra filas e o ponto de saturação.
- Ruim, porque sob falha a fila cresce sem limite e mistura o custo da falha com o da sobrecarga.
### Ganchos de falha no nó
- Bom, porque dá controle fino (ex.: ligar o bizantino no meio da rodada).
- Ruim, porque o binário testado deixa de ser o de produção e o código ganha caminhos só de teste.
### Uma rede longa com falhas em sequência
- Bom, porque é mais rápido.
- Ruim, porque uma falha contamina a medida da seguinte.

## Conceito de Sistemas Distribuídos
Injeção de falhas e avaliação experimental: separar segurança (conferida por invariantes no
fim) de vivacidade (medida no tempo), e distinguir "não aconteceu" de "não pode acontecer".
