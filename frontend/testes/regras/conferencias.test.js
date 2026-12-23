import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import {
  conferirArquivo,
  conferirEmail,
  conferirNomeUsuario,
  conferirPreenchido,
  conferirSenha,
} from '../../pagina/scripts/regras/conferencias.js';
import { textosConferencia } from '../../pagina/scripts/regras/textos.js';

const LIMITE_EM_BYTES = 500 * 1024 * 1024;

describe('conferencias antes de chamar o servidor', () => {
  test('deve exigir um valor preenchido', () => {
    assert.equal(conferirPreenchido('', 'Informe a senha.'), 'Informe a senha.');
    assert.equal(conferirPreenchido('algo', 'Informe a senha.'), '');
  });

  test('deve aceitar so nomes de usuario dentro das regras do cadastro', () => {
    for (const nome of ['ana', 'marina.costa', 'a_b-c.9', 'a'.repeat(30)]) {
      assert.equal(conferirNomeUsuario(nome), '', nome);
    }
    for (const nome of ['', 'ab', 'a'.repeat(31), 'Marina', 'josé', 'com espaco']) {
      assert.equal(conferirNomeUsuario(nome), textosConferencia.nomeInvalido, nome);
    }
  });

  test('deve recusar e-mails sem dominio completo', () => {
    for (const email of ['ana@exemplo.com', 'ana+fiap@exemplo.com.br']) {
      assert.equal(conferirEmail(email), '', email);
    }
    for (const email of ['', 'ana', 'ana@exemplo', 'ana@exemplo.', 'ana@.com', 'a b@exemplo.com', 'a@b@exemplo.com']) {
      assert.equal(conferirEmail(email), textosConferencia.emailInvalido, email);
    }
  });

  test('deve contar os caracteres da senha, e nao os bytes', () => {
    assert.equal(conferirSenha('1234567'), textosConferencia.senhaInvalida);
    assert.equal(conferirSenha('12345678'), '');
    assert.equal(conferirSenha('🎬'.repeat(7)), textosConferencia.senhaInvalida);
    assert.equal(conferirSenha('🎬'.repeat(128)), '');
    assert.equal(conferirSenha('a'.repeat(129)), textosConferencia.senhaInvalida);
  });

  test('deve recusar arquivo que nao e video', () => {
    assert.equal(conferirArquivo({ name: 'aula.MP4', size: 10 }), '');
    assert.equal(conferirArquivo({ name: 'anotacoes.txt', size: 10 }), textosConferencia.formatoRecusado);
    assert.equal(conferirArquivo({ name: 'mp4', size: 10 }), textosConferencia.formatoRecusado);
  });

  test('deve aceitar o video no limite de 500 MB e recusar um byte acima', () => {
    assert.equal(conferirArquivo({ name: 'aula.mp4', size: LIMITE_EM_BYTES }), '');
    assert.equal(conferirArquivo({ name: 'aula.mp4', size: LIMITE_EM_BYTES + 1 }), textosConferencia.muitoGrande);
  });
});
