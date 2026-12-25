'use strict';
const crypto = require('crypto');
const Alexa = require('ask-sdk-core');
const cfg = require('./config');
const eva = require('./eva-client');
const { slow } = require('./speech');
const { prefixForIntent } = require('./prefixes');
const reminders = require('./reminders');

let secrets;
try {
  secrets = require('./secrets');
} catch (e) {
  secrets = { EVA_URL: '', EVA_TOKEN: '' };
}

const say = (t) => slow(t, cfg.PROSODY);
const REPROMPT = 'Pode falar, estou ouvindo.';
const FALHA = 'Desculpe, não consegui falar com a Eva agora. Tente de novo daqui a pouco, ou chame o Júnior.';
const PENDENTE = 'Ainda estou pensando. Quando quiser a resposta, diga: pode falar.';

// Id estável por usuário: a conversa e a memória continuam entre uma abertura e outra.
function evaSessionId(handlerInput) {
  const uid = Alexa.getUserId(handlerInput.requestEnvelope);
  return 'alexa-' + crypto.createHash('sha256').update(uid).digest('hex').slice(0, 32);
}

function reply(handlerInput, text) {
  return handlerInput.responseBuilder.speak(say(text)).reprompt(say(REPROMPT)).getResponse();
}

// Resposta progressiva ("um instante") enquanto o EVA pensa; falha silenciosa.
async function progressive(handlerInput) {
  try {
    const { requestId } = handlerInput.requestEnvelope.request;
    const client = handlerInput.serviceClientFactory.getDirectiveServiceClient();
    await client.enqueue(
      { header: { requestId }, directive: { type: 'VoicePlayer.Speak', speech: say('Um instante, deixa eu pensar.') } },
      handlerInput.requestEnvelope.context.System.apiEndpoint,
      handlerInput.requestEnvelope.context.System.apiAccessToken,
    );
  } catch (e) {
    console.log('progressive falhou', e.message);
  }
}

// Roda `call(timeoutMs)` com o orçamento de tempo da Alexa e fala "um instante" se demorar.
async function withBudget(handlerInput, started, call) {
  const remaining = () => Math.max(500, cfg.DEADLINE_MS - (Date.now() - started));
  const waitMs = Math.max(500, cfg.DEADLINE_MS - 800 - (Date.now() - started));
  const p = call(remaining(), waitMs);
  let done = false;
  p.then(() => { done = true; }, () => { done = true; });
  await Promise.race([p.catch(() => {}), new Promise((r) => setTimeout(r, cfg.PROGRESSIVE_AFTER_MS))]);
  if (!done) await progressive(handlerInput);
  return p;
}

function answer(handlerInput, r) {
  if (r && r.pending) return reply(handlerInput, PENDENTE);
  if (r && r.reply) return reply(handlerInput, r.reply);
  return reply(handlerInput, FALHA);
}

async function converse(handlerInput, text) {
  const started = Date.now();
  const sid = evaSessionId(handlerInput);
  try {
    const r = await withBudget(handlerInput, started, (timeout, wait) => eva.chat(secrets, sid, text, timeout, wait));
    return answer(handlerInput, r);
  } catch (e) {
    console.log('erro EVA', e.message);
    return reply(handlerInput, FALHA);
  }
}

const LaunchRequestHandler = {
  canHandle: (h) => Alexa.getRequestType(h.requestEnvelope) === 'LaunchRequest',
  handle: (h) => reply(h, `Oi, ${cfg.NOME}! Eu sou a Eva. Pode falar, estou ouvindo.`),
};

const ConversaHandler = {
  canHandle: (h) => Alexa.getRequestType(h.requestEnvelope) === 'IntentRequest'
    && prefixForIntent(Alexa.getIntentName(h.requestEnvelope)) !== null,
  handle(h) {
    const prefix = prefixForIntent(Alexa.getIntentName(h.requestEnvelope));
    const fala = (Alexa.getSlotValue(h.requestEnvelope, 'fala') || '').trim();
    const text = [prefix, fala].filter(Boolean).join(' ');
    if (!text) return reply(h, 'Não entendi. Pode repetir devagar?');
    return converse(h, text);
  },
};

const YesNoHandler = {
  canHandle: (h) => Alexa.getRequestType(h.requestEnvelope) === 'IntentRequest'
    && ['AMAZON.YesIntent', 'AMAZON.NoIntent'].includes(Alexa.getIntentName(h.requestEnvelope)),
  handle: (h) => converse(h, Alexa.getIntentName(h.requestEnvelope) === 'AMAZON.YesIntent' ? 'sim' : 'não'),
};

const PodeFalarHandler = {
  canHandle: (h) => Alexa.getRequestType(h.requestEnvelope) === 'IntentRequest'
    && Alexa.getIntentName(h.requestEnvelope) === 'PodeFalarIntent',
  async handle(h) {
    const started = Date.now();
    try {
      const r = await withBudget(h, started, (timeout, wait) => eva.result(secrets, evaSessionId(h), timeout, wait));
      if (r && r.error && !r.pending) return reply(h, 'Não tenho nada pendente. Pode me perguntar.');
      return answer(h, r);
    } catch (e) {
      console.log('erro EVA', e.message);
      return reply(h, FALHA);
    }
  },
};

const ConfigurarLembretesHandler = {
  canHandle: (h) => Alexa.getRequestType(h.requestEnvelope) === 'IntentRequest'
    && Alexa.getIntentName(h.requestEnvelope) === 'ConfigurarLembretesIntent',
  handle: (h) => reminders.setup(h, cfg, say),
};

const HelpHandler = {
  canHandle: (h) => Alexa.getRequestType(h.requestEnvelope) === 'IntentRequest'
    && Alexa.getIntentName(h.requestEnvelope) === 'AMAZON.HelpIntent',
  handle: (h) => reply(h, 'Pode conversar comigo, por exemplo: como está o tempo hoje? Para parar, diga tchau.'),
};

const StopHandler = {
  canHandle: (h) => Alexa.getRequestType(h.requestEnvelope) === 'IntentRequest'
    && ['AMAZON.StopIntent', 'AMAZON.CancelIntent', 'AMAZON.NavigateHomeIntent'].includes(Alexa.getIntentName(h.requestEnvelope)),
  handle: (h) => h.responseBuilder.speak(say('Tchau, até logo!')).withShouldEndSession(true).getResponse(),
};

const FallbackHandler = {
  canHandle: (h) => Alexa.getRequestType(h.requestEnvelope) === 'IntentRequest'
    && Alexa.getIntentName(h.requestEnvelope) === 'AMAZON.FallbackIntent',
  handle: (h) => reply(h, 'Não entendi direito. Pode repetir devagar, do começo?'),
};

const SessionEndedHandler = {
  canHandle: (h) => Alexa.getRequestType(h.requestEnvelope) === 'SessionEndedRequest',
  handle: (h) => h.responseBuilder.getResponse(),
};

const ErrorHandler = {
  canHandle: () => true,
  handle(h, error) {
    console.log('erro', error && error.stack);
    return reply(h, FALHA);
  },
};

exports.handler = Alexa.SkillBuilders.custom()
  .addRequestHandlers(
    LaunchRequestHandler, ConversaHandler, YesNoHandler, PodeFalarHandler,
    ConfigurarLembretesHandler, HelpHandler, StopHandler, FallbackHandler, SessionEndedHandler,
  )
  .addErrorHandlers(ErrorHandler)
  .withApiClient(new Alexa.DefaultApiClient())
  .lambda();

exports._test = { evaSessionId, withBudget, setSecrets: (s) => { secrets = s; } };
