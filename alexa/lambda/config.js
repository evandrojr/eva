'use strict';
// Ajustes que o dono pode editar. Nada aqui é segredo.
module.exports = {
  LOCALE: 'pt-BR',
  DEFAULT_TIMEZONE: 'America/Bahia',
  NOME: 'dona Zete',
  // Fala devagar e mais alto (SSML). Rate em %; volume vai de x-soft a x-loud.
  PROSODY: { rate: '85%', volume: 'x-loud' },
  // Orçamento total por resposta (a Alexa corta em ~8 s).
  DEADLINE_MS: 7000,
  // Depois deste tempo sem resposta, fala "um instante" (resposta progressiva).
  PROGRESSIVE_AFTER_MS: 2500,
  // Lembretes recorrentes diários criados por "configurar lembretes".
  // Mantenha o texto genérico; a planilha de remédios continua sendo a fonte da verdade.
  LEMBRETES: [
    { hora: '08:00', texto: 'Dona Zete, hora do remédio da manhã. Confira a caixinha de remédios.' },
    { hora: '14:00', texto: 'Dona Zete, hora do remédio da tarde. Confira a caixinha de remédios.' },
    { hora: '22:00', texto: 'Dona Zete, hora do remédio da noite. Confira a caixinha de remédios.' },
  ],
};
