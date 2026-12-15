// node --test landing/worker/
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { pickFolder } from './lang.js';

const cases = [
  [undefined, 'en', 'no header'],
  ['', 'en', 'empty header'],
  ['en-GB,en;q=0.9', 'en', 'English'],
  ['fr-FR,fr;q=0.9,en;q=0.8', 'fr', 'fr-FR'],
  ['FR', 'fr', 'case does not matter'],
  ['it-IT', 'it', 'it-IT'],
  ['de-CH', 'de', 'de-CH'],
  ['es-419,es;q=0.9', 'es', 'Latin American Spanish'],
  ['pt-BR,pt;q=0.9', 'pt-br', 'pt-BR'],
  ['pt-PT', 'pt-br', 'pt-PT goes to the pt-BR page'],
  ['pt', 'pt-br', 'bare pt'],
  ['de;q=0.1,it;q=0.9', 'it', 'q-values beat the order'],
  ['nl-NL,nl;q=0.9,fr;q=0.8', 'fr', 'first supported language by preference'],
  ['nl', 'en', 'unknown language'],
  ['ja, zh;q=0.8', 'en', 'only unknown languages'],
  ['*', 'en', 'wildcard'],
  ['fr;q=0, it', 'it', 'q=0 means not acceptable'],
  ['fr;q=abc', 'en', 'malformed q-value is ignored'],
  ['  es ; q=0.5 , de ; q=0.4 ', 'es', 'spaces'],
  ['es_ES', 'es', 'underscore separator'],
];

for (const [header, folder, name] of cases) {
  test(name + ' → /' + folder + '/', () => assert.equal(pickFolder(header), folder));
}
