# 0013 — Antientropia do gossip (inventário e pedido)

- Status: aceita
- Data: 2026-12-09

## Contexto e problema
O gossip (ADR 0012) repassa cada transação uma vez, aos pares conectados naquele instante.
A camada p2p não guarda o que não conseguiu entregar (ADR 0011). Um nó que estava fora do ar,
ou cuja conexão caiu no momento do repasse, nunca recebe a transação. Como os nós voltam a
concordar sobre o conjunto de transações pendentes depois de uma falha?

## Critérios de decisão
- Recuperar o que se perdeu sem depender de que a falha seja percebida no momento certo.
- Não reenviar transações inteiras que o outro lado já tem.
- Mensagens limitadas: nada que um par malicioso mande pode crescer sem fim.

## Opções consideradas
- **Inventário (`inv`) e pedido (`getdata`): ao conectar e periodicamente**
- Reenviar o pool inteiro a cada reconexão
- Só ao reconectar, sem rodada periódica

## Decisão
- `inv {hashes}`: este nó anuncia os hashes do pool ao par. Enviado quando o nó vê o par
  conectar (conferência a cada 1 s) e a cada 10 s para todos os pares conectados.
- `getdata {hashes}`: resposta com só os hashes que faltam no pool de quem recebeu o `inv`.
- Quem recebe `getdata` devolve cada transação pedida que tiver, como mensagem `tx` comum,
  que passa pela mesma validação e deduplicação do ADR 0012.
- Cada lista tem no máximo 500 hashes de 64 hex minúsculos; o inventário grande vai em partes.
  Lista maior, malformada ou com hash inválido é ignorada por inteiro.

### Consequências
- Positivas: depois de uma queda ou partição, os pools convergem em até um intervalo.
- Positivas: só os hashes (64 bytes cada) circulam até alguém precisar da transação.
- Negativas: a rodada periódica reenvia o inventário mesmo com os pools iguais. Com 4 nós e
  pools pequenos o custo é baixo; para pools grandes, trocar a lista por um resumo (raiz
  Merkle ou filtro de Bloom) e só detalhar quando os resumos diferirem.
- Negativas: uma transação descartada de todos os pools (por pool cheio) não volta.

## Prós e contras das opções
### `inv` + `getdata`
- Bom, porque separa "o que eu tenho" de "me mande", e só transfere o que falta.
### Reenviar o pool inteiro
- Ruim, porque manda transações completas que o outro já tem, e pode passar do limite de
  1 MiB por mensagem (ADR 0010).
### Só ao reconectar
- Ruim, porque não cobre uma mensagem perdida sem queda de conexão (prazo de escrita
  estourado, fila cheia) nem um nó que conectou enquanto este estava ocupado.

## Conceito de Sistemas Distribuídos
Antientropia: réplicas comparam periodicamente o que têm e trocam só a diferença, até
convergirem (consistência eventual). Combina com a difusão epidêmica: a difusão é rápida mas
pode perder mensagens; a antientropia é lenta mas garante que nada fica para trás.
