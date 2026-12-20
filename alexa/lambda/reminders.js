'use strict';
// Lembretes recorrentes pela API de Reminders da Alexa.
// Só é possível criar lembretes durante uma sessão aberta pelo usuário e depois que
// ele concede a permissão "Lembretes" no app Alexa. Por isso o fluxo é:
// "Alexa, fala com a Eva" -> "configurar lembretes".

const PERMISSION = 'alexa::alerts:reminders:skill:readwrite';

// Próxima ocorrência de HH:MM no fuso, como "YYYY-MM-DDTHH:MM:00" (hora local, sem offset).
function nextLocalTime(hhmm, timeZone, now = new Date()) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(now).reduce((a, p) => ({ ...a, [p.type]: p.value }), {});
  let date = `${parts.year}-${parts.month}-${parts.day}`;
  const nowMin = Number(parts.hour) * 60 + Number(parts.minute);
  const [h, m] = hhmm.split(':').map(Number);
  // margem de 2 min: o horário precisa estar no futuro quando chegar à API
  if (h * 60 + m <= nowMin + 2) {
    const d = new Date(Date.UTC(Number(parts.year), Number(parts.month) - 1, Number(parts.day) + 1));
    date = d.toISOString().slice(0, 10);
  }
  return `${date}T${hhmm}:00`;
}

function buildReminder(item, timeZone, locale, now) {
  return {
    requestTime: (now || new Date()).toISOString(),
    trigger: {
      type: 'SCHEDULED_ABSOLUTE',
      scheduledTime: nextLocalTime(item.hora, timeZone, now),
      timeZoneId: timeZone,
      recurrence: { freq: 'DAILY' },
    },
    alertInfo: { spokenInfo: { content: [{ locale, text: item.texto }] } },
    pushNotification: { status: 'ENABLED' },
  };
}

async function create(endpoint, token, body, fetchImpl = fetch) {
  const res = await fetchImpl(`${endpoint}/v1/alerts/reminders`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error(`Reminders API HTTP ${res.status}`);
}

async function setup(h, cfg, say) {
  const sys = h.requestEnvelope.context.System;
  const granted = sys.user && sys.user.permissions && sys.user.permissions.consentToken;
  if (!granted) {
    return h.responseBuilder
      .speak(say('Para criar os lembretes, preciso de uma permissão. Abra o aplicativo Alexa no celular e aceite o cartão que enviei.'))
      .withAskForPermissionsConsentCard([PERMISSION])
      .withShouldEndSession(true)
      .getResponse();
  }
  let tz = cfg.DEFAULT_TIMEZONE;
  try {
    const ups = h.serviceClientFactory.getUpsServiceClient();
    tz = (await ups.getSystemTimeZone(sys.device.deviceId)) || tz;
  } catch (e) {
    console.log('fuso padrão em uso', e.message);
  }
  try {
    for (const item of cfg.LEMBRETES) {
      await create(sys.apiEndpoint, sys.apiAccessToken, buildReminder(item, tz, cfg.LOCALE));
    }
  } catch (e) {
    console.log('lembretes falharam', e.message);
    return h.responseBuilder
      .speak(say('Não consegui criar os lembretes agora. Peça ajuda ao Júnior.'))
      .withShouldEndSession(true)
      .getResponse();
  }
  return h.responseBuilder
    .speak(say(`Pronto! Criei ${cfg.LEMBRETES.length} lembretes por dia.`))
    .withShouldEndSession(true)
    .getResponse();
}

module.exports = { setup, nextLocalTime, buildReminder, PERMISSION };
