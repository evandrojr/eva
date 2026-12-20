#!/usr/bin/env node
'use strict';
// Gera skill-package/interactionModels/custom/pt-BR.json a partir de lambda/prefixes.js.
// Uso: node alexa/scripts/build-model.js
const fs = require('fs');
const path = require('path');
const { PREFIXES, FILLERS, intentName } = require('../lambda/prefixes');

function buildModel() {
  const carriers = [
    ...Object.entries(PREFIXES).map(([key, word]) => [key, word]),
    ...Object.entries(FILLERS).map(([key, word]) => [key, word]),
  ];
  const intents = carriers.map(([key, word]) => ({
    name: intentName(key),
    slots: [{ name: 'fala', type: 'AMAZON.SearchQuery' }],
    samples: [`${word} {fala}`],
  }));
  return {
    interactionModel: {
      languageModel: {
        invocationName: 'eva',
        intents: [
          { name: 'AMAZON.CancelIntent', samples: [] },
          { name: 'AMAZON.HelpIntent', samples: [] },
          { name: 'AMAZON.StopIntent', samples: [] },
          { name: 'AMAZON.NavigateHomeIntent', samples: [] },
          { name: 'AMAZON.FallbackIntent', samples: [] },
          { name: 'AMAZON.YesIntent', samples: [] },
          { name: 'AMAZON.NoIntent', samples: [] },
          {
            name: 'PodeFalarIntent',
            slots: [],
            samples: ['pode falar', 'já pensou', 'e então', 'pronto', 'já tem a resposta', 'qual é a resposta'],
          },
          {
            name: 'ConfigurarLembretesIntent',
            slots: [],
            samples: ['configurar lembretes', 'criar lembretes de remédio', 'ativar lembretes'],
          },
          ...intents,
        ],
        types: [],
      },
    },
  };
}

if (require.main === module) {
  const out = path.join(__dirname, '..', 'skill-package', 'interactionModels', 'custom', 'pt-BR.json');
  fs.writeFileSync(out, JSON.stringify(buildModel(), null, 2) + '\n');
  console.log('escrito', out);
}
module.exports = { buildModel };
