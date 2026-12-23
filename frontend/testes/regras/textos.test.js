import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import {
  textoContinuarEnvios,
  textoManterAberta,
  textoSairComEnvios,
  textoSoltar,
} from '../../pagina/scripts/regras/textos.js';

describe('textos que mudam com a quantidade', () => {
  test('deve concordar com um envio e com varios', () => {
    assert.equal(textoManterAberta(1), 'Mantenha esta página aberta: falta 1 envio.');
    assert.equal(textoManterAberta(3), 'Mantenha esta página aberta: faltam 3 envios.');
    assert.equal(textoSairComEnvios(1), 'Sair e cancelar 1 envio?');
    assert.equal(textoSairComEnvios(3), 'Sair e cancelar 3 envios?');
    assert.match(textoContinuarEnvios(1), /^O envio que faltava continua assim/);
    assert.match(textoContinuarEnvios(3), /^Os 3 envios que faltavam continuam assim/);
  });

  test('deve omitir a quantidade quando o navegador nao a informa', () => {
    assert.equal(textoSoltar(undefined), 'Solte para enviar');
    assert.equal(textoSoltar(1), 'Solte para enviar 1 arquivo');
    assert.equal(textoSoltar(2), 'Solte para enviar 2 arquivos');
  });
});
