'use strict';
// Cliente HTTP do endpoint /api/alexa do EVA. Usa o fetch nativo do Node 18+.

async function request(secrets, path, init, timeoutMs, fetchImpl = fetch) {
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), timeoutMs);
  try {
    const res = await fetchImpl(secrets.EVA_URL.replace(/\/+$/, '') + path, {
      ...init,
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${secrets.EVA_TOKEN}`,
      },
      signal: ctl.signal,
    });
    if (!res.ok) throw new Error(`EVA respondeu HTTP ${res.status}`);
    return await res.json();
  } finally {
    clearTimeout(timer);
  }
}

// Envia a fala; devolve {reply, pending, error}.
function chat(secrets, sessionId, text, timeoutMs, waitMs, fetchImpl) {
  return request(
    secrets,
    '/api/alexa/chat',
    { method: 'POST', body: JSON.stringify({ text, session_id: sessionId, wait_ms: waitMs }) },
    timeoutMs,
    fetchImpl,
  );
}

// Busca a resposta de uma conversa que ficou pendente.
function result(secrets, sessionId, timeoutMs, waitMs, fetchImpl) {
  const q = `session_id=${encodeURIComponent(sessionId)}&wait_ms=${waitMs}`;
  return request(secrets, `/api/alexa/result?${q}`, { method: 'GET' }, timeoutMs, fetchImpl);
}

module.exports = { chat, result };
