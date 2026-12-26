import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import { dia, diaEHora, quantidadeImagens, tamanho } from '../../pagina/scripts/regras/formatos.js';

const MEGABYTE = 1024 * 1024;
const agora = new Date(2026, 11, 23, 15, 0);

describe('formatos', () => {
  test('deve mostrar o tamanho em MB, com uma casa so abaixo de 10', () => {
    assert.equal(tamanho(0), '0 MB');
    assert.equal(tamanho(1), '0,1 MB');
    assert.equal(tamanho(2.5 * MEGABYTE), '2,5 MB');
    assert.equal(tamanho(182.4 * MEGABYTE), '182 MB');
  });

  test('deve mostrar o ano so quando ele nao e o atual', () => {
    assert.equal(dia(new Date(2026, 11, 30), agora), '30/12');
    assert.equal(dia(new Date(2027, 0, 2), agora), '02/01/2027');
  });

  test('deve trocar o dia por hoje e ontem', () => {
    assert.equal(diaEHora(new Date(2026, 11, 23, 9, 5), agora), 'hoje às 09:05');
    assert.equal(diaEHora(new Date(2026, 11, 22, 23, 59), agora), 'ontem às 23:59');
    assert.equal(diaEHora(new Date(2026, 11, 21, 8, 0), agora), '21/12 às 08:00');
  });

  test('deve reconhecer ontem na virada do ano', () => {
    assert.equal(diaEHora(new Date(2026, 11, 31, 10, 0), new Date(2027, 0, 1, 10, 0)), 'ontem às 10:00');
  });

  test('deve usar o singular para uma imagem', () => {
    assert.equal(quantidadeImagens(1), '1 imagem');
    assert.equal(quantidadeImagens(1234), '1.234 imagens');
  });
});
