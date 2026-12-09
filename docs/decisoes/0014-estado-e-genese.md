# 0014 — Estado das contas e gênese

- Status: aceita
- Data: 2026-12-09

## Contexto e problema
Para uma transação confirmar, o nó precisa de um estado: quanto cada conta tem e qual o
próximo nonce. Os quatro nós precisam chegar ao mesmo estado sem trocar o estado entre si,
só as transações. Qual é o estado inicial e quais regras transformam um estado no seguinte?

## Critérios de decisão
- Determinismo: o mesmo estado inicial e as mesmas transações, na mesma ordem, dão o mesmo
  estado em qualquer nó.
- Dinheiro não é criado nem destruído depois do gênese.
- Uma transação recusada dentro do bloco não pode travar a conta de quem a enviou.

## Opções consideradas
- **Saldo insuficiente dentro do bloco: a transação falha e gasta o nonce**
- Saldo insuficiente: o bloco inteiro é inválido
- Saldo insuficiente: a transação é ignorada e o nonce não avança

## Decisão
- Conta: `saldo` (`uint64`) e `próximo nonce`. Conta desconhecida vale saldo 0 e nonce 0.
- Gênese fixo, igual em todos os nós: 1 000 000 CC para a torneira, cuja chave é derivada da
  semente pública `coincoin/genesis/torneira` (chave de teste, como a dos vetores). A soma
  do gênese precisa caber em `uint64`.
- Aplicar uma transferência:
  1. Nonce diferente do esperado → a transação não pode estar no bloco (`INVALID_NONCE`);
     o estado não muda.
  2. Valor maior que o saldo → **falha** (`INSUFFICIENT_FUNDS`): o nonce avança, os saldos
     não mudam.
  3. Senão, debita o remetente, credita o destino e avança o nonce.
- Transferência para si mesmo é permitida (só gasta o nonce).
- Implementação em `node/internal/state`.

### Consequências
- Positivas: a soma dos saldos é sempre 1 000 000 (invariante testada com 200 transações
  aleatórias); réplicas que aplicam a mesma sequência chegam ao mesmo estado.
- Positivas: é o mesmo comportamento do nó simulado do app (o mock já gasta o nonce na falha).
- Negativas: a chave da torneira é pública; qualquer um com o código pode gastar dela.
  Aceitável num laboratório; numa rede real, o gênese teria chaves secretas.
- Negativas: sem taxa, uma transação que falha não custa nada a quem a enviou.

## Prós e contras das opções
### Falha e gasta o nonce
- Bom, porque a sequência de nonces continua e a próxima transação da conta vale.
- Bom, porque o resultado (`failed`) fica registrado e o app consegue mostrá-lo.
### Bloco inválido
- Ruim, porque o produtor só sabe o saldo final depois de ordenar o bloco; duas transações
  pendentes válidas isoladamente (o gasto duplo do mock) derrubariam o bloco inteiro.
### Ignorar sem gastar o nonce
- Ruim, porque o app não teria como saber o resultado, e a transação poderia ser reincluída
  mais tarde, quando o saldo bastasse, contra a vontade de quem a enviou.

## Conceito de Sistemas Distribuídos
Máquina de estados replicada: cada nó é uma cópia da mesma máquina determinística. Basta
concordar sobre a ordem das entradas (as transações nos blocos) para todos concordarem sobre
o estado. Concordar sobre essa ordem é exatamente o papel do consenso (fase 7).
