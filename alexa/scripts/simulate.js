#!/usr/bin/env node
'use strict';
// Simula pedidos da Alexa contra a skill (lambda/index.js) usando o EVA real.
// Uso: EVA_URL=https://... EVA_TOKEN=... node alexa/scripts/simulate.js [intent] [fala]
//   intent padrão Fala_oque, fala padrão "remédio eu tomo às oito horas"
// Sem EVA_URL/EVA_TOKEN, usa lambda/secrets.js.
const path = require('path');
const { handler, _test } = require(path.join(__dirname, '../lambda/index.js'));

if (process.env.EVA_URL && process.env.EVA_TOKEN) {
  _test.setSecrets({ EVA_URL: process.env.EVA_URL, EVA_TOKEN: process.env.EVA_TOKEN });
}

function envelope(request) {
  const sys = { user: { userId: 'amzn1.ask.account.SIMULADO' }, application: { applicationId: 'amzn1.ask.skill.simulado' },
    device: { deviceId: 'amzn1.ask.device.simulado', supportedInterfaces: {} },
    apiEndpoint: 'https://api.amazonalexa.com', apiAccessToken: 'simulado' };
  return {
    version: '1.0',
    session: { new: request.type === 'LaunchRequest', sessionId: 'amzn1.echo-api.session.simulado',
      user: sys.user, application: sys.application },
    context: { System: sys },
    request: { requestId: 'amzn1.echo-api.request.' + Date.now(), timestamp: new Date().toISOString(), locale: 'pt-BR', ...request },
  };
}

const invoke = (env) => new Promise((ok, ko) => handler(env, {}, (e, r) => (e ? ko(e) : ok(r))));

(async () => {
  const intent = process.argv[2] || 'Fala_oque';
  const fala = process.argv[3] || 'remédio eu tomo às oito horas';
  const t0 = Date.now();
  const launch = await invoke(envelope({ type: 'LaunchRequest' }));
  console.log('LaunchRequest ->', launch.response.outputSpeech.ssml);
  const t1 = Date.now();
  const res = await invoke(envelope({ type: 'IntentRequest', dialogState: 'COMPLETED',
    intent: { name: intent, confirmationStatus: 'NONE', slots: { fala: { name: 'fala', value: fala, confirmationStatus: 'NONE' } } } }));
  console.log(`${intent}("${fala}") em ${Date.now() - t1} ms ->`, res.response.outputSpeech.ssml);
  console.log('sessão aberta:', res.response.shouldEndSession !== true, '| total', Date.now() - t0, 'ms');
})().catch((e) => { console.error(e); process.exit(1); });
