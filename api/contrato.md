# Contrato da API — Coincoin

Fonte da verdade da comunicação entre o app e os nós. Rascunho: será refinado durante a fase 1.

## Convenções
- JSON com campos em `camelCase`.
- Hash da transação: SHA-256 dos bytes de `publicKey` seguidos dos bytes do `payload`
  (`SHA-256(publicKey ‖ payload)`), em hexadecimal minúsculo (64 caracteres).
- Endereço: primeiros 20 bytes do SHA-256 dos bytes de `publicKey` (ver "Chave pública"),
  em hexadecimal minúsculo (40 caracteres).
- Altura (`height`): número do bloco; o gênese é 0.
- Valores (`amount`, `balance`, `nonce`, `height`): número JSON inteiro sem sinal (`uint64`).
  Nunca string, nunca ponto flutuante.
- Datas (`timestamp`): segundos Unix, inteiro.
- Erros: `{"error": {"code": "...", "message": "...", "details": {...}}}`. Clientes tratam
  pelo `code`; `message` é só para leitura humana.

## Endpoints

| Método | Rota | Função |
|---|---|---|
| POST | `/tx` | Envia transação assinada (202 nova, 200 já conhecida) |
| GET | `/tx/{hash}` | Status: pending, confirmed, failed |
| GET | `/accounts/{address}` | Saldo, próximo nonce e altura |
| GET | `/accounts/{address}/txs` | Transações da conta (enviadas e recebidas) |
| GET | `/blocks/latest` | Último bloco confirmado |
| GET | `/blocks/{height}` | Bloco por altura |
| GET | `/contracts/{address}/state` | Estado de um contrato (fase 9; ainda não existe) |
| GET | `/peers` | Nós conhecidos (fase 10; ainda não existe: o app usa uma lista fixa) |
| GET | `/health` | Status do nó e altura |

## Envelope de transação
```json
{ "payload": "<base64>", "signature": "<base64 DER>", "publicKey": "<base64 DER>" }
```
Payload decodificado:
```json
{ "type": "transfer", "to": "<endereço>", "amount": 10, "nonce": 4 }
```
- `type`: `"transfer"`.
- `to`: endereço de 40 hex minúsculos.
- `amount`: inteiro **maior que zero**. Uma transferência de 0 não muda saldo, mas gastaria
  nonce e espaço no bloco; sem taxa, seria spam de graça.
- `nonce`: inteiro, próximo nonce do remetente.

### Bytes assinados
- O cliente gera o JSON do payload **uma vez**, assina esses bytes e os envia em base64.
- O nó verifica a assinatura **sobre os bytes recebidos**, antes de interpretar o JSON.
- Ninguém reserializa o payload: ordem de campos e espaços não importam, valem os bytes.
- O hash da transação é `SHA-256(publicKey ‖ payload)`: os 91 bytes da chave pública seguidos
  desses mesmos bytes do payload. A chave entra porque o payload não diz quem envia: sem ela,
  duas contas que mandassem o mesmo valor, ao mesmo destino e com o mesmo nonce teriam o mesmo
  hash. A assinatura não entra. Reenviar os mesmos bytes é seguro:
  o nó reconhece o hash e responde 200 (idempotência).
- O remetente é derivado de `publicKey`; não vai no payload.

### Assinatura
- Algoritmo: **ECDSA na curva P-256 (secp256r1) com SHA-256**.
- A assinatura é calculada **sobre os bytes do payload**. O SHA-256 faz parte do algoritmo:
  o cliente não aplica hash antes (não assinar o hash da transação).
- `signature`: estrutura ASN.1 DER `SEQUENCE { r INTEGER, s INTEGER }`, de 70 a 72 bytes
  em geral, em base64.
- ECDSA é aleatório: assinar o mesmo payload duas vezes gera assinaturas diferentes, ambas
  válidas. Como o hash da transação não cobre a assinatura, as duas são **a mesma transação**
  (o nó responde 200 na segunda).

### Chave pública
- `publicKey`: `SubjectPublicKeyInfo` DER (X.509) de uma chave P-256 com ponto **não
  comprimido**, sempre 91 bytes, em base64.
- O nó recusa qualquer outra curva ou codificação, inclusive o ponto comprimido da mesma
  chave: o endereço é derivado desses bytes exatos, então duas codificações da mesma chave
  seriam duas contas.

### Ordem de validação no nó
1. Decodificar o base64 dos três campos → senão `MALFORMED`.
2. Ler `publicKey` como P-256 em 91 bytes → senão `MALFORMED`.
3. Verificar `signature` sobre os bytes do payload → senão `INVALID_SIGNATURE`.
4. Só então interpretar o JSON do payload e conferir os campos acima (inclusive
   `amount` maior que zero) → senão `MALFORMED`.
5. Transação já conhecida (pendente, confirmada ou falha) → 200 com o estado atual. Vem
   antes das regras de estado: sem isso, reenviar uma transação já confirmada cairia em
   `INVALID_NONCE`, e o reenvio deixaria de ser idempotente.
6. Regras de estado → `INVALID_NONCE`, `INSUFFICIENT_FUNDS`:
   - o nonce precisa ser exatamente o `nextNonce` confirmado mais as transações pendentes
     dessa conta que **este** nó conhece (a "janela" é de um só valor);
   - `amount` não pode passar do saldo **confirmado**. Os pendentes não são descontados:
     duas transações que juntas passam do saldo são aceitas aqui, e a segunda fica `failed`
     no bloco.
   - Esta conferência é uma resposta antecipada, não a autoridade: o bloco revalida tudo, e
     outro nó pode ter visto pendentes diferentes.

Equivalências: Swift `P256.Signing.PublicKey.derRepresentation` e
`ECDSASignature.derRepresentation`; Go `x509.ParsePKIXPublicKey` e `ecdsa.VerifyASN1`.

## Respostas

### `POST /tx`
202 (nova) ou 200 (já conhecida). Corpo igual ao de `GET /tx/{hash}`: uma transação já
conhecida pode estar `confirmed` ou `failed`, não só `pending`.

### `GET /tx/{hash}`
```json
{ "hash": "<64 hex>", "status": "confirmed", "height": 1480, "failureCode": null }
```
- `status`: `pending`, `confirmed` ou `failed`.
- `height`: presente só quando `confirmed`; `null` nos demais.
- `failureCode`: presente só quando `failed` (um código da tabela de erros); `null` nos demais.
- Hash desconhecido: 404 `TX_NOT_FOUND`.

### `GET /accounts/{address}`
```json
{ "address": "<40 hex>", "balance": 1250, "nextNonce": 5, "height": 1482 }
```
- `balance`: saldo no estado **confirmado**, na altura `height`.
- Conta desconhecida: 200 com `balance` 0 e `nextNonce` 0 (carteira nova não é erro).

### `GET /accounts/{address}/txs?limit=50&before={height}`
```json
{
  "items": [
    { "hash": "<64 hex>", "from": "<40 hex>", "to": "<40 hex>", "amount": 300, "nonce": 3,
      "status": "confirmed", "height": 1480, "failureCode": null, "timestamp": 1794700000 }
  ],
  "nextBefore": 1402
}
```
- Enviadas e recebidas pela conta, da mais nova para a mais antiga.
- **Só transações confirmadas** (`status` sempre `confirmed`, com `height`): é o histórico
  da cadeia. Pendentes e falhas das próprias transações o app já conhece, porque foi ele
  quem as enviou, e as acompanha por `GET /tx/{hash}`.
- `timestamp`: hora do bloco em que a transação foi confirmada.
- `limit`: padrão 50, máximo 100. `before`: só transações em altura menor que esta.
- **Uma página nunca corta um bloco ao meio.** Se o limite cair no meio de um bloco, as
  demais transações desse bloco entram na mesma página (a página pode passar de `limit`).
  Sem isso, o cursor por altura pularia o resto do bloco na página seguinte.
- `nextBefore`: valor de `before` para a próxima página; `null` quando acabou.

### `GET /health`
```json
{ "nodeId": "n2", "status": "ok", "height": 1482 }
```
- `status`: `ok` ou `syncing`.

### `GET /blocks/latest` e `GET /blocks/{height}`
```json
{ "height": 1480, "hash": "<64 hex>", "previous": "<64 hex>", "timestamp": 1794700000,
  "producer": "n1", "txRoot": "<64 hex>", "txs": ["<64 hex>", "..."] }
```
- `txs`: hashes das transações do bloco, na ordem em que foram aplicadas.
- `producer`: o validador que propôs o bloco na rodada em que ele foi decidido. Quem
  decidiu foi um quórum de validadores (ADR 0020); o certificado com os votos circula entre
  os nós e não aparece nesta resposta.
- Altura desconhecida: 404 `BLOCK_NOT_FOUND`.

## Bloco

### Gênese
Altura 0, `timestamp` 0, `producer` vazio, nenhuma transação. O `previous` do gênese é a
**impressão dos saldos iniciais**:

- uma linha por conta, `<endereço> <saldo>\n`, com o endereço em hex minúsculo e o saldo em
  decimal, sem zeros à esquerda;
- linhas em ordem crescente de endereço;
- `previous` = SHA-256 desse texto em UTF-8, em hex minúsculo.

Os saldos não viram transações, mas entram no hash do bloco 0 por esse campo, e daí em todos
os blocos seguintes. Um nó com outros saldos iniciais tem outro bloco 0 e recusa o bloco 1
dos demais ("não encadeia"), em vez de aceitar os mesmos blocos e chegar a outros saldos.

### Hash do bloco
SHA-256 dos bytes do cabeçalho, nesta ordem e sem separadores:

| Campo | Bytes |
|---|---|
| `height` | 8, inteiro big-endian |
| `previous` | 32 (o hash anterior em binário) |
| `timestamp` | 8, inteiro big-endian com sinal |
| tamanho de `producer` | 1 |
| `producer` | o id em UTF-8, no máximo 64 bytes |
| `txRoot` | 32 |

As transações entram no hash só pela `txRoot`: mudar, tirar, acrescentar ou reordenar uma
transação muda a raiz e, com ela, o hash do bloco.

### Raiz Merkle (`txRoot`)
- Folha: `SHA-256(0x00 ‖ hash da transação)`, com o hash da transação em binário (32 bytes).
- Nó interno: `SHA-256(0x01 ‖ esquerda ‖ direita)`.
- Cada nível junta as folhas duas a duas, na ordem do bloco; se sobra uma no fim, ela sobe
  sem ser duplicada.
- Bloco sem transações: `txRoot` = `SHA-256` de nenhum byte.
- Os prefixos `0x00` e `0x01` impedem que um nó interno se passe por folha; não duplicar a
  última folha impede que dois blocos diferentes tenham a mesma raiz.

### Regras de um bloco válido
1. `height` é a altura do último bloco mais 1, e `previous` é o hash dele.
2. `timestamp` não é menor que o do bloco anterior.
3. `producer` não é vazio e tem no máximo 64 bytes; no máximo 1000 transações.
4. `txRoot` confere com as transações.
5. Cada transação passa pela validação do envelope (seção "Ordem de validação no nó",
   passos 1 a 4) e, aplicada na ordem, tem o nonce esperado. Saldo insuficiente não invalida
   o bloco: a transação fica `failed` com `INSUFFICIENT_FUNDS` e o nonce é gasto.

Se qualquer regra falhar, o bloco inteiro é recusado e o estado não muda.

## Códigos de erro
| Código | HTTP | Significado |
|---|---|---|
| MALFORMED | 400 | Base64, chave pública ou payload inválido (inclui valor zero) |
| INVALID_SIGNATURE | 422 | Assinatura não confere |
| INSUFFICIENT_FUNDS | 422 | Saldo insuficiente no estado confirmado |
| INVALID_NONCE | 409 | Nonce diferente do próximo esperado (confirmados + pendentes conhecidos) |
| TX_NOT_FOUND | 404 | Hash de transação desconhecido |
| BLOCK_NOT_FOUND | 404 | Altura de bloco ainda não existe |
| SYNCING | 503 | Nó sincronizando |
| INTERNAL | 500 | Erro interno do nó; o resultado de um `POST /tx` é desconhecido |

Clientes devem tolerar códigos novos (tratar como erro genérico), não falhar ao decodificá-los.

### O que o cliente conclui de cada falha
- Não conseguiu conectar (recusado, host desconhecido, sem rede): o pedido **não** chegou ao
  nó; pode tentar outro nó.
- Prazo estourado, conexão caída no meio, 5xx ou resposta que não segue este contrato: o
  pedido **pode** ter sido processado. Para `POST /tx`, o resultado é desconhecido: o cliente
  reenvia os mesmos bytes (ao mesmo nó ou a outro) ou consulta `GET /tx/{hash}`.
- Resposta 2xx que fala de outra coisa (outro hash, outro endereço) é tratada como resposta
  inválida.

## Pedido de pagamento (QR code)
Formato que uma carteira mostra para receber e outra lê para enviar. Não passa pelo nó.
```
coincoin:<endereço>
coincoin:<endereço>?amount=<uint64>
```
- Quem gera usa minúsculas. Quem lê aceita esquema e endereço em maiúsculas.
- `amount`: inteiro decimal maior que zero, só dígitos. Se for inválido ou repetido, o
  pedido inteiro é recusado (nunca é ignorado em silêncio).
- Parâmetros desconhecidos são ignorados. Parâmetros que começam com `req-` são
  obrigatórios: se o leitor não os conhece, recusa o pedido.
- Leitores também aceitam o endereço puro (40 hex), sem esquema.
- No QR code, a URI vai em UTF-8 com correção de erros nível M (ADR 0009).

## Riscos conhecidos
- Sem `chainId`: uma transação assinada vale em qualquer rede Coincoin com o mesmo estado.
  Aceitável numa rede única de laboratório.
