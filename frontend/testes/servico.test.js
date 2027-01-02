import assert from 'node:assert/strict';
import { afterEach, beforeEach, describe, mock, test } from 'node:test';
import * as servico from '../pagina/scripts/servico.js';

function criarArmazenamento() {
  const valores = new Map();
  return {
    getItem: (chave) => valores.get(chave) ?? null,
    setItem: (chave, valor) => valores.set(chave, valor),
    removeItem: (chave) => valores.delete(chave),
  };
}

const responder = (status, corpo) => new Response(corpo && JSON.stringify(corpo), { status });

/* Guarda o pedido, e o teste dispara os eventos do navegador. */
class EnvioSimulado extends EventTarget {
  static ultimo;
  upload = new EventTarget();
  cabecalhos = {};
  constructor() {
    super();
    EnvioSimulado.ultimo = this;
  }
  open(metodo, caminho) {
    Object.assign(this, { metodo, caminho });
  }
  setRequestHeader(nome, valor) {
    this.cabecalhos[nome] = valor;
  }
  send(formulario) {
    this.formulario = formulario;
  }
  abort() {
    this.dispatchEvent(new Event('abort'));
  }
  terminar(status, corpo) {
    Object.assign(this, { status, responseText: JSON.stringify(corpo) });
    this.dispatchEvent(new Event('load'));
  }
}

describe('comunicacao com a API', () => {
  let chamada;

  beforeEach(() => {
    Object.defineProperty(globalThis, 'sessionStorage', { value: criarArmazenamento(), configurable: true });
    globalThis.XMLHttpRequest = EnvioSimulado;
    chamada = mock.method(globalThis, 'fetch');
  });
  afterEach(() => mock.restoreAll());

  async function entrarCom(token) {
    chamada.mock.mockImplementationOnce(async () => responder(200, { token }), chamada.mock.callCount());
    return servico.entrar({ nomeUsuario: 'marina', senha: 'senha-de-teste' });
  }

  test('deve guardar a sessao ao entrar e apaga-la ao sair', async () => {
    assert.equal(servico.retomarSessao(), null);
    assert.deepEqual(await entrarCom('token-1'), { nomeUsuario: 'marina' });
    assert.deepEqual(servico.retomarSessao(), { nomeUsuario: 'marina' });
    servico.sair();
    assert.equal(servico.retomarSessao(), null);
  });

  test('deve tratar como nenhuma a sessao guardada que nao da para ler', () => {
    sessionStorage.setItem('fiapx.sessao', 'lixo');
    assert.equal(servico.retomarSessao(), null);
  });

  test('deve mandar o token ao listar os videos', async () => {
    await entrarCom('token-1');
    chamada.mock.mockImplementation(async () => responder(200, { videos: [{ id: '1' }] }));
    assert.deepEqual(await servico.listarVideos(), [{ id: '1' }]);
    assert.equal(chamada.mock.calls.at(-1).arguments[1].headers.Authorization, 'Bearer token-1');
  });

  test('deve traduzir o erro do servidor para o codigo que a pagina usa', async () => {
    chamada.mock.mockImplementation(async () => responder(401, { codigo: 'CREDENCIAIS_INVALIDAS', mensagem: 'Incorretos.' }));
    await assert.rejects(servico.entrar({}), { codigo: 'credenciais', message: 'Incorretos.' });
  });

  test('deve reconhecer o zip apagado pelo prazo e o link de senha que nao vale mais', async () => {
    const recusar = (status, codigo) =>
      chamada.mock.mockImplementation(async () => responder(status, { codigo, mensagem: 'A mensagem.' }));
    recusar(410, 'ARQUIVO_EXPIRADO');
    await assert.rejects(servico.baixarZip({ id: '1' }), { codigo: 'zip-vencido', message: 'A mensagem.' });
    recusar(400, 'LINK_SENHA_INVALIDO');
    await assert.rejects(servico.trocarSenha({}), { codigo: 'link', message: 'A mensagem.' });
  });

  test('deve dizer de qual campo e o erro', async () => {
    chamada.mock.mockImplementation(async () => responder(409, { codigo: 'EMAIL_EM_USO', mensagem: 'Já usado.' }));
    await assert.rejects(servico.criarConta({}), { codigo: 'campo', campos: { email: 'Já usado.' } });
  });

  test('deve tratar como falta de conexao a rede fora e a resposta que nao e dos servicos', async () => {
    chamada.mock.mockImplementation(async () => {
      throw new TypeError('rede fora');
    });
    await assert.rejects(servico.listarVideos(), { codigo: 'conexao', message: '' });
    chamada.mock.mockImplementation(async () => new Response('<html>502</html>', { status: 502 }));
    await assert.rejects(servico.listarVideos(), { codigo: 'conexao' });
  });

  test('deve apagar a sessao quando o servidor recusa o token', async () => {
    await entrarCom('token-1');
    chamada.mock.mockImplementation(async () => responder(401, { codigo: 'TOKEN_INVALIDO', mensagem: 'Expirou.' }));
    await assert.rejects(servico.listarVideos(), { codigo: 'sessao' });
    assert.equal(servico.retomarSessao(), null);
  });

  test('deve repetir com o token novo o pedido que saiu com o anterior', async () => {
    await entrarCom('token-1');
    chamada.mock.mockImplementation(async (caminho, { headers }) => {
      if (headers.Authorization === 'Bearer token-2') return responder(200, { videos: [] });
      await entrarCom('token-2');
      return responder(401, { codigo: 'TOKEN_INVALIDO', mensagem: 'Expirou.' });
    });
    assert.deepEqual(await servico.listarVideos(), []);
    assert.deepEqual(servico.retomarSessao(), { nomeUsuario: 'marina' });
  });

  describe('envio de video', () => {
    const arquivo = new File(['conteudo'], 'aula.mp4');
    let andamento;
    let controle;
    let envio;

    beforeEach(async () => {
      await entrarCom('token-1');
      andamento = [];
      controle = new AbortController();
      envio = servico.enviarVideo({ codigo: 'codigo-1', arquivo, sinal: controle.signal, aoAvancar: (bytes) => andamento.push(bytes) });
    });

    test('deve mandar o arquivo com o token e devolver o video recebido', async () => {
      const { ultimo } = EnvioSimulado;
      assert.deepEqual([ultimo.metodo, ultimo.caminho], ['POST', '/api/videos']);
      assert.equal(ultimo.cabecalhos.Authorization, 'Bearer token-1');
      assert.equal(ultimo.cabecalhos['Codigo-Envio'], 'codigo-1');
      assert.equal(ultimo.formulario.get('arquivo').name, 'aula.mp4');
      ultimo.terminar(202, { id: '1' });
      assert.deepEqual(await envio, { id: '1' });
    });

    test('nao deve passar do tamanho do arquivo no andamento', () => {
      for (const loaded of [3, arquivo.size + 200]) {
        EnvioSimulado.ultimo.upload.dispatchEvent(Object.assign(new Event('progress'), { loaded }));
      }
      assert.deepEqual(andamento, [3, arquivo.size]);
    });

    test('deve traduzir a recusa do servidor', async () => {
      EnvioSimulado.ultimo.terminar(503, { codigo: 'SERVICO_SATURADO', mensagem: 'Cheio.' });
      await assert.rejects(envio, { codigo: 'cheio', message: 'Cheio.' });
    });

    test('deve mandar de novo, com o token novo, o envio que saiu com o anterior', async () => {
      const primeiro = EnvioSimulado.ultimo;
      await entrarCom('token-2');
      primeiro.terminar(401, { codigo: 'TOKEN_INVALIDO', mensagem: 'Expirou.' });
      assert.notEqual(EnvioSimulado.ultimo, primeiro);
      assert.equal(EnvioSimulado.ultimo.cabecalhos.Authorization, 'Bearer token-2');
      assert.equal(EnvioSimulado.ultimo.cabecalhos['Codigo-Envio'], 'codigo-1');
      EnvioSimulado.ultimo.terminar(202, { id: '1' });
      assert.deepEqual(await envio, { id: '1' });
    });

    test('deve avisar que a conexao caiu', async () => {
      EnvioSimulado.ultimo.dispatchEvent(new Event('error'));
      await assert.rejects(envio, { codigo: 'conexao' });
    });

    test('deve interromper o envio cancelado', async () => {
      controle.abort();
      await assert.rejects(envio, { name: 'AbortError' });
    });
  });
});
