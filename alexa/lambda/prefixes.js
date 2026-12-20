'use strict';
// A Alexa não captura fala 100% livre: todo slot AMAZON.SearchQuery exige uma frase
// de apoio ("carrier phrase") ao lado. Para não perder a primeira palavra da mãe
// ("como", "quero", "estou"...), cada início comum vira uma intent própria
// (Fala_<chave>) e o handler devolve a palavra ao texto. Palavras de enchimento
// que é descartada (veja FILLERS).
// Este arquivo também alimenta scripts/build-model.js.
const PREFIXES = {
  eu: 'eu', me: 'me', como: 'como', oque: 'o que', o: 'o', a: 'a', que: 'que',
  quando: 'quando', onde: 'onde', porque: 'por que', qual: 'qual', quem: 'quem',
  quero: 'quero', preciso: 'preciso', pode: 'pode', voce: 'você', estou: 'estou',
  to: 'tô', hoje: 'hoje', tem: 'tem', tomei: 'tomei', ja: 'já', nao: 'não',
  minha: 'minha', meu: 'meu', vou: 'vou', fui: 'fui', esta: 'está', e: 'é',
  bomdia: 'bom dia', boatarde: 'boa tarde', boanoite: 'boa noite', sinto: 'sinto',
  dormi: 'dormi', comi: 'comi', ontem: 'ontem', ainda: 'ainda', isso: 'isso',
};

// Frases de apoio de enchimento: a palavra falada é descartada do texto.
const FILLERS = {
  diga: 'diga', olha: 'olha', entao: 'então', escuta: 'escuta', conta: 'conta', fala: 'fala',
};

function intentName(key) { return `Fala_${key}`; }

function prefixForIntent(name) {
  if (!name || !name.startsWith('Fala_')) return null;
  const key = name.slice(5);
  const has = (o) => Object.prototype.hasOwnProperty.call(o, key);
  if (has(PREFIXES)) return PREFIXES[key];
  if (has(FILLERS)) return '';
  return null;
}

module.exports = { PREFIXES, FILLERS, intentName, prefixForIntent };
