'use strict';

function escapeXml(s) {
  return String(s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

// Envolve o texto em SSML devagar e alto, com pausa curta após cada frase.
function slow(text, { rate, volume }) {
  const body = escapeXml(text).replace(/([.!?])\s+/g, '$1 <break time="400ms"/> ');
  return `<speak><prosody rate="${rate}" volume="${volume}">${body}</prosody></speak>`;
}

module.exports = { escapeXml, slow };
