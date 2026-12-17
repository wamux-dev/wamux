# Envio Seguro: Aquecimento e Pacing

O WhatsApp pune comportamento robótico — e números novos pagam o preço
primeiro. Este guia reúne as práticas conservadoras para reduzir o risco de
restrição ao usar o WaMux (e qualquer engine não oficial: whatsmeow,
Baileys ou automação de browser compartilham o mesmo risco).

Pacing **reduz** o padrão robótico; não elimina o risco. Para volume
comercial em escala, o caminho suportado é a API oficial (Cloud API/WABA).

## Aquecimento de número novo

Números recém-criados passam por um período de vigilância. Progressão
conservadora recomendada pela comunidade de operadores:

| Fase | O que fazer |
|---|---|
| Dia 0 | Completar o perfil com calma (foto real, nome de pessoa, status simples). Não enviar mensagens nem entrar em grupos. |
| Dias 1–4 | Conversar apenas com contatos que já salvaram seu número. Poucas mensagens espaçadas. |
| Dias 5–7 | 10–20 conversas curtas/dia, com variação — nada de texto idêntico para vários destinatários. |
| Semana 2 | Até ~10 contatos novos/dia; mídia liberada gradualmente; 1–2 grupos. |
| Semanas 3–4 | 50–100 mensagens/dia, subindo devagar com pacing ligado. |
| Mês 2+ | Volumes de produção (200–500/dia) mantendo espaçamento humano. |

Sinais de alerta (reduza volume drasticamente por 2–3 dias — "hibernação" —
respondendo só a quem te procura): mensagens entregues sem confirmação,
código 463 repetido, desconexões frequentes, avisos do WhatsApp.

Gatilhos clássicos de banimento: mesmo texto para muitos destinatários,
volume alto de número novo, disparos em rajada sem pausa, mensagens para
quem nunca salvou seu número e automação de status em servidores.

## Pacing entre envios (WaMux)

O WaMux espaça os envios de cada instância por um atraso base + jitter
uniforme aleatório, reservando slots em ordem (envios concorrentes não
disparam juntos depois de dormir o mesmo tempo).

### Por instância

Defina `sendDelayMs` e `sendJitterMs` (inteiros, ms, `0` = sem pacing) na
criação/conexão da instância — são os campos `sendDelayMs`/`sendJitterMs`
da instância, atualizáveis via `POST /instance/connect`:

```json
{
  "sendDelayMs": 3000,
  "sendJitterMs": 9000
}
```

Com esses valores, cada envio espera em média ~7,5 s após o anterior
(base 3 s + jitter uniforme de 0–9 s). Valores são limitados a 60 s.

### Padrão do deployment (todas as instâncias)

```env
WAMUX_SEND_DELAY_MS=3000
WAMUX_SEND_JITTER_MS=9000
```

O campo da instância (> 0) vence o padrão global; `0` na instância significa
"usar o padrão". Para desligar por completo, zere os dois (instância e env).

### O que o pacing não faz

- Não substitui o aquecimento: número novo com pacing alto ainda é número novo.
- Não limita volume diário — combine com seus próprios controles de campanha.
- O atraso por requisição (`delay` no corpo do envio, com presença de
  digitação) é ortogonal: pacing espaça entre envios; `delay` adia um envio
  específico e é limitado a 10 s.

## Timeout, reconexão e retries

O envio síncrono (`/send/*`) tem duas janelas configuráveis:

```env
SEND_TIMEOUT_SECONDS=60
SEND_RECONNECT_WAIT_SECONDS=45
```

- `SEND_TIMEOUT_SECONDS` (padrão 60): deadline de uma tentativa de entrega —
  inclui esperar o cliente reconectar, a fila de envio por instância e a
  resposta do `SendMessage` do hypermeow.
- `SEND_RECONNECT_WAIT_SECONDS` (padrão 45): quando a instância está
  desconectada ou reconectando, o envio espera até essa janela (limitada
  também pelo deadline do envio) por um cliente conectado, relendo o ponteiro
  do client a cada verificação, e usa o cliente novo depois da reconexão.
  Se a janela vencer sem reconexão, a requisição falha.

### Retries seguros (sem duplicar)

- Só são repetidas falhas de socket que comprovadamente aconteceram **antes**
  do envio (por exemplo `websocket not connected` ou cliente desconectado
  antes de entrar no envio). O backoff é curto e respeita o deadline.
- Timeout, cancelamento de contexto, `timed out waiting for message send
  response` e erros de resposta/servidor **não** são repetidos: a mensagem pode
  ter sido entregue mesmo sem confirmação. A resposta é erro para o chamador;
  use `Idempotency-Key` (`/send/operations`) para decidir uma nova tentativa
  com segurança.
- O WaMux serializa as entregas por instância com uma fila que respeita o
  contexto antes de chamar o hypermeow. Limitação do engine atual: o
  `messageSendLock` interno do hypermeow não verifica o contexto depois de
  adquirido; chamadas diretas fora do `sendService` (presença/calls) ainda
  podem disputar esse lock por breves instantes.
