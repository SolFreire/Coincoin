# 0017 — O hash da transação inclui a chave pública

- Status: aceita (corrige a definição anterior do contrato)
- Data: 2026-12-09

## Contexto e problema
O contrato definia o hash da transação como `SHA-256(payload)`. O payload não tem campo de
remetente: quem envia é derivado de `publicKey`. No experimento do F5c, uma transferência da
torneira (10 CC para `b0b0…`, nonce 0) teve exatamente o mesmo hash que o caso
`transferencia-valida` dos vetores, assinado pela Alice. Duas transações de contas diferentes
eram, para o sistema, a mesma.

Consequências do defeito:
- A segunda transação era tratada como "já conhecida" (gossip e `POST /tx` com 200) e nunca
  entrava num bloco.
- `GET /tx/{hash}` não tinha como distinguir as duas.
- Um atacante podia bloquear a transação de alguém mandando antes, da própria conta, um
  payload idêntico.

Com nonces começando em 0 e valores redondos, a colisão é comum, não teórica.

## Opções consideradas
- **`SHA-256(publicKey ‖ payload)`**
- Acrescentar o campo `from` ao payload
- Incluir a assinatura no hash

## Decisão
O hash da transação passa a ser `SHA-256(publicKey ‖ payload)`, com os 91 bytes da chave
pública seguidos dos bytes do payload. A assinatura continua fora. O contrato, o app, o nó e
os vetores de teste mudam juntos.

### Consequências
- Positivas: contas diferentes nunca compartilham hash; a mesma conta reenviando os mesmos
  bytes continua com o mesmo hash (idempotência mantida).
- Positivas: a variante maleável da assinatura continua sendo a mesma transação.
- Negativas: todos os hashes de transação anteriores mudam (laboratório, sem dados a migrar).
- Negativas: o hash não é mais "do payload"; quem o calcula precisa da chave pública também.

## Prós e contras das opções
### Chave + payload
- Bom, porque a chave tem tamanho fixo (91 bytes), então a concatenação não é ambígua, e o
  remetente fica ligado ao hash sem mudar o formato do payload.
### Campo `from` no payload
- Ruim, porque repete uma informação que já vem da chave e abre a chance de as duas
  discordarem; exigiria uma regra a mais ("from precisa bater com a chave").
### Incluir a assinatura
- Ruim, porque ECDSA é aleatório: reenviar com assinatura nova mudaria o hash e quebraria a
  idempotência (o problema de maleabilidade que o contrato evita desde o 6a).

## Conceito de Sistemas Distribuídos
Identidade de mensagens: um identificador usado para deduplicar e acompanhar precisa ser
único para mensagens diferentes e estável para a mesma mensagem reenviada. Faltava a primeira
propriedade. O defeito só apareceu com duas implementações e dados reais (o vetor e o teste
no Docker), o que reforça o valor de testar contra um oráculo comum.
