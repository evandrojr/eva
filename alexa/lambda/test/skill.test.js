'use strict';
const test = require('node:test');
const assert = require('node:assert');
const { buildModel } = require('../../scripts/build-model');
const { slow, escapeXml } = require('../speech');
const { nextLocalTime, buildReminder } = require('../reminders');
const { prefixForIntent, PREFIXES, FILLERS } = require('../prefixes');
const evaClient = require('../eva-client');

test('modelo: toda intent de fala tem slot SearchQuery com frase de apoio', () => {
  const m = buildModel().interactionModel.languageModel;
  const falas = m.intents.filter((i) => i.name.startsWith('Fala_'));
  assert.strictEqual(falas.length, Object.keys(PREFIXES).length + Object.keys(FILLERS).length);
  for (const i of falas) {
    assert.strictEqual(i.slots[0].type, 'AMAZON.SearchQuery');
    for (const s of i.samples) assert.match(s, /^\S.* \{fala\}$/, i.name);
    assert.match(i.name, /^[A-Za-z_]+$/);
  }
  assert.strictEqual(m.invocationName, 'eva');
});

test('modelo gerado está em dia com prefixes.js', () => {
  const file = require('../../skill-package/interactionModels/custom/pt-BR.json');
  assert.deepStrictEqual(file, buildModel());
});

test('prefixos devolvem a palavra inicial', () => {
  assert.strictEqual(prefixForIntent('Fala_oque'), 'o que');
  assert.strictEqual(prefixForIntent('Fala_diga'), '');
  assert.strictEqual(prefixForIntent('PodeFalarIntent'), null);
  assert.strictEqual(prefixForIntent('Fala_inexistente'), null);
});

test('SSML: devagar, alto, escapado e com pausas', () => {
  const out = slow('Oi & tchau. Até logo!', { rate: '85%', volume: 'x-loud' });
  assert.match(out, /^<speak><prosody rate="85%" volume="x-loud">/);
  assert.match(out, /Oi &amp; tchau\. <break time="400ms"\/> Até logo!/);
  assert.strictEqual(escapeXml('<a>'), '&lt;a&gt;');
});

test('lembrete: horário futuro hoje, passado vira amanhã (fuso Bahia)', () => {
  const now = new Date('2026-12-21T11:00:00Z'); // 08:00 em Salvador (UTC-3)
  assert.strictEqual(nextLocalTime('14:00', 'America/Bahia', now), '2026-12-21T14:00:00');
  assert.strictEqual(nextLocalTime('08:00', 'America/Bahia', now), '2026-12-22T08:00:00');
  const body = buildReminder({ hora: '22:00', texto: 'x' }, 'America/Bahia', 'pt-BR', now);
  assert.strictEqual(body.trigger.recurrence.freq, 'DAILY');
  assert.strictEqual(body.alertInfo.spokenInfo.content[0].locale, 'pt-BR');
});

test('cliente EVA: envia token Bearer e corpo esperado', async () => {
  let seen;
  const fake = async (url, init) => { seen = { url, init }; return { ok: true, json: async () => ({ reply: 'oi' }) }; };
  const r = await evaClient.chat({ EVA_URL: 'https://x.ts.net/', EVA_TOKEN: 'tok' }, 'sid', 'olá', 1000, 5000, fake);
  assert.strictEqual(r.reply, 'oi');
  assert.strictEqual(seen.url, 'https://x.ts.net/api/alexa/chat');
  assert.strictEqual(seen.init.headers.Authorization, 'Bearer tok');
  assert.deepStrictEqual(JSON.parse(seen.init.body), { text: 'olá', session_id: 'sid', wait_ms: 5000 });
});

test('cliente EVA: HTTP de erro vira exceção', async () => {
  const fake = async () => ({ ok: false, status: 401 });
  await assert.rejects(() => evaClient.result({ EVA_URL: 'https://x', EVA_TOKEN: 't' }, 's', 1000, 1000, fake), /401/);
});

function envelope(request) {
  return {
    version: '1.0',
    session: { new: false, sessionId: 's', user: { userId: 'amzn1.ask.account.TESTE' }, application: { applicationId: 'a' } },
    context: { System: { user: { userId: 'amzn1.ask.account.TESTE' }, application: { applicationId: 'a' },
      device: { deviceId: 'd' }, apiEndpoint: 'https://api.amazonalexa.com', apiAccessToken: 't' } },
    request: { requestId: 'r', timestamp: new Date().toISOString(), locale: 'pt-BR', ...request },
  };
}

const invoke = (handler, env) => new Promise((ok, ko) => handler(env, {}, (e, r) => (e ? ko(e) : ok(r))));

test('handler: abertura fala devagar e mantém a sessão aberta', async () => {
  const { handler } = require('../index');
  const res = await invoke(handler, envelope({ type: 'LaunchRequest' }));
  assert.match(res.response.outputSpeech.ssml, /rate="85%" volume="x-loud"/);
  assert.notStrictEqual(res.response.shouldEndSession, true);
  assert.ok(res.response.reprompt);
});

test('handler: fala vira texto com prefixo e vai ao EVA com id estável', async () => {
  const { handler, _test } = require('../index');
  _test.setSecrets({ EVA_URL: 'https://x.ts.net', EVA_TOKEN: 'tok' });
  const calls = [];
  global.fetch = async (url, init) => {
    calls.push(JSON.parse(init.body));
    return { ok: true, json: async () => ({ reply: 'Hoje está sol.' }) };
  };
  const res = await invoke(handler, envelope({
    type: 'IntentRequest',
    intent: { name: 'Fala_como', confirmationStatus: 'NONE', slots: { fala: { name: 'fala', value: 'está o tempo', confirmationStatus: 'NONE' } } },
  }));
  assert.strictEqual(calls[0].text, 'como está o tempo');
  assert.match(calls[0].session_id, /^alexa-[0-9a-f]{32}$/);
  assert.match(res.response.outputSpeech.ssml, /Hoje está sol\./);
  assert.notStrictEqual(res.response.shouldEndSession, true);
});

test('handler: EVA fora do ar gera aviso falado, sem erro', async () => {
  const { handler } = require('../index');
  global.fetch = async () => { throw new Error('rede'); };
  const res = await invoke(handler, envelope({
    type: 'IntentRequest',
    intent: { name: 'AMAZON.YesIntent', confirmationStatus: 'NONE' },
  }));
  assert.match(res.response.outputSpeech.ssml, /não consegui falar com a Eva/);
});

test('handler: pendente orienta a dizer "pode falar"', async () => {
  const { handler } = require('../index');
  global.fetch = async () => ({ ok: true, json: async () => ({ pending: true }) });
  const res = await invoke(handler, envelope({
    type: 'IntentRequest',
    intent: { name: 'Fala_eu', confirmationStatus: 'NONE', slots: { fala: { name: 'fala', value: 'estou com sono', confirmationStatus: 'NONE' } } },
  }));
  assert.match(res.response.outputSpeech.ssml, /pode falar/);
});
