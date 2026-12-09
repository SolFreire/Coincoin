# 0011 — Conexões entre nós e detecção de falhas

- Status: aceita
- Data: 2026-12-08

## Contexto e problema
Com o formato das mensagens definido (ADR 0010), os nós precisam se conectar de fato.
Quatro perguntas aparecem juntas: quem abre a conexão entre dois nós, como cada lado sabe
com quem está falando, como perceber que um par falhou, e o que fazer quando ele volta.

## Critérios de decisão
- Exatamente uma conexão TCP por par, sem coordenação extra para decidir qual.
- Um par calado precisa ser percebido mesmo que a conexão continue aberta.
- Suspeitar de um par não pode ser tratado como certeza.
- Um nó que cai e volta deve se reconectar sozinho, sem reiniciar os outros.

## Opções consideradas
- **Quem disca:** o de menor id disca para o de maior / os dois discam e descartam a duplicada
- **Detecção:** batimentos (ping) + prazo de leitura / só o keepalive do TCP
- **Ao detectar:** suspeitar e depois derrubar (dois limites) / derrubar direto (um limite)

## Decisão
- **O nó de menor id disca; o de maior id espera.** Os dois chegam à mesma conclusão
  comparando os ids, sem trocar mensagem. Um hello de um par que deveria esperar é recusado.
- **Apresentação (hello) nos dois sentidos.** Quem disca diz quem é; quem aceita confere se
  o id está na configuração e responde com o próprio id; quem discou confere se o endereço
  respondeu com o id esperado. Prazo de 3 s para a apresentação inteira.
- **Batimentos a cada 1 s.** O ping carrega o instante do envio pelo relógio monotônico do
  próprio remetente; o par devolve o número no pong, e o remetente calcula o RTT. Nenhum
  relógio de outra máquina é comparado.
- **Dois limites de silêncio:** 3 s sem receber nada deixa o par **suspeito** (só registro);
  6 s derrubam a conexão (prazo de leitura). Qualquer mensagem conta como sinal de vida.
- **Reconexão com backoff exponencial** de 200 ms até 5 s, feita por quem disca.
- **Conexão nova substitui a antiga** do mesmo par: a antiga pode estar meio-aberta.
- Implementação em `node/internal/p2p`.

### Consequências
- Positivas: uma conexão por par, sem disputa; a reconexão é invisível para as camadas acima.
- Positivas: o log separa os três casos — par fechou a conexão, par calado, nó desligando.
- Negativas: o hello **não é autenticado**. Qualquer processo que conheça o endereço e um id
  válido pode se passar por outro nó. Resolver exige chaves por nó e hello assinado, o que
  fica para a fase do consenso bizantino (fase 7).
- Negativas: quem espera depende de quem disca para voltar a falar; se o de menor id estiver
  fora do ar, a conexão só volta quando ele voltar (o que é o comportamento desejado).
- Negativas: mensagens enviadas enquanto um par está desconectado se perdem nesta camada.
  Recuperar o que foi perdido é papel do gossip e da sincronização (fases 4 e 5).

## Prós e contras das opções
### Menor id disca
- Bom, porque é determinístico e não precisa de mensagem extra.
- Ruim, porque a regra depende de todos terem a mesma lista de ids (o que já é exigido).
### Os dois discam e descartam a duplicada
- Ruim, porque, se os dois discarem ao mesmo tempo, cada um pode descartar uma conexão
  diferente e sobrar nenhuma; resolver isso exige justamente uma regra de desempate.
### Keepalive do TCP
- Ruim, porque os prazos padrão são de minutos ou horas e variam por sistema operacional, e
  ele não percebe um processo vivo mas travado (o kernel continua respondendo por ele).
### Um limite só
- Ruim, porque perde a distinção entre "não sei se morreu" e "desisti de esperar".

## Conceito de Sistemas Distribuídos
**Detector de falhas por timeout.** Em um sistema assíncrono, um nó lento e um nó morto são
indistinguíveis por tempo finito (FLP). O detector, portanto, só *suspeita*, e pode errar:
o log registra "a suspeita era falsa" quando um par suspeito volta a falar. Com prazos
crescentes, ele se aproxima de um detector "eventualmente perfeito" (◇P) sob sincronia parcial.

**Quebra de simetria sem coordenação.** "Quem disca" é decidido por uma regra que todos
calculam igual, como a escolha do proponente por rodízio no consenso.

**Conexão meio-aberta.** Quando uma máquina some sem fechar o socket, o outro lado continua
achando a conexão aberta. Só um prazo de aplicação revela o problema.
