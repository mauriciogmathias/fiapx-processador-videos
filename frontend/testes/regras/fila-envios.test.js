import assert from 'node:assert/strict';
import { afterEach, beforeEach, describe, mock, test } from 'node:test';
import { criarFilaEnvios } from '../../pagina/scripts/regras/fila-envios.js';
import { criarItens } from '../../pagina/scripts/regras/itens.js';
import { textosConferencia, textosPagina } from '../../pagina/scripts/regras/textos.js';

const criarArquivo = (name, size = 100) => ({ name, size });
const criarFalha = (codigo, texto = '') => Object.assign(new Error(texto), { codigo });

/* Cada chamada fica parada ate o teste dizer como ela termina. */
function criarServicoControlado() {
  const chamadas = [];
  return {
    chamadas,
    enviarVideo({ codigo, arquivo, aoAvancar, sinal }) {
      return new Promise((resolver, rejeitar) => {
        chamadas.push({ codigo, nome: arquivo.name, aoAvancar, sinal, concluir: resolver, falhar: rejeitar });
        sinal.addEventListener('abort', () => rejeitar(sinal.reason));
      });
    },
  };
}

const esperarRespostas = () => new Promise((resolver) => setImmediate(resolver));

describe('fila de envios', () => {
  let itens;
  let servico;
  let fila;
  let aoAcrescentar;
  let aoMudar;
  let aoReceber;
  let aoTerminarSessao;

  beforeEach(() => {
    mock.timers.enable({ apis: ['setTimeout'] });
    itens = criarItens();
    servico = criarServicoControlado();
    aoAcrescentar = mock.fn();
    aoMudar = mock.fn();
    aoReceber = mock.fn();
    aoTerminarSessao = mock.fn();
    fila = criarFilaEnvios({ itens, servico, aoAcrescentar, aoMudar, aoReceber, aoTerminarSessao });
  });

  afterEach(() => mock.timers.reset());

  const nomesEnviados = () => servico.chamadas.map(({ nome }) => nome);
  const itemDe = (nome) =>
    aoAcrescentar.mock.calls
      .flatMap(({ arguments: [novos] }) => novos)
      .find(({ envio, video }) => (envio ?? video).nomeArquivo === nome);
  const itensAvisados = () => aoMudar.mock.calls.map(({ arguments: [item] }) => item);
  const esgotarRepeticoes = async () => {
    for (let indice = 0; indice < 5; indice += 1) {
      await falhar(indice, criarFalha('servidor'));
      mock.timers.runAll();
    }
    await falhar(5, criarFalha('servidor'));
  };
  const concluir = async (indice) => {
    const { nome, concluir: responder } = servico.chamadas[indice];
    responder({ id: nome, nomeArquivo: nome, status: 'RECEBIDO' });
    await esperarRespostas();
  };
  const falhar = async (indice, falha) => {
    servico.chamadas[indice].falhar(falha);
    await esperarRespostas();
  };

  test('deve enviar dois arquivos por vez, na ordem em que foram escolhidos', async () => {
    fila.acrescentar(['um.mp4', 'dois.mp4', 'tres.mp4'].map((nome) => criarArquivo(nome)));
    assert.deepEqual(nomesEnviados(), ['um.mp4', 'dois.mp4']);
    await concluir(0);
    assert.deepEqual(nomesEnviados(), ['um.mp4', 'dois.mp4', 'tres.mp4']);
  });

  test('deve trocar o envio pelo video quando o servidor aceita', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    const item = itemDe('aula.mp4');
    aoMudar.mock.resetCalls();
    await concluir(0);
    assert.equal(item.envio, undefined);
    assert.equal(item.video.id, 'aula.mp4');
    assert.deepEqual(itensAvisados(), [item]);
    assert.equal(aoReceber.mock.callCount(), 1);
  });

  test('deve guardar o andamento do envio e avisar a tela', () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    const item = itemDe('aula.mp4');
    aoMudar.mock.resetCalls();
    servico.chamadas[0].aoAvancar(42);
    assert.equal(item.envio.enviadoBytes, 42);
    assert.deepEqual(itensAvisados(), [item]);
  });

  test('nao deve chamar o servidor com arquivo recusado', () => {
    fila.acrescentar([criarArquivo('anotacoes.txt')]);
    const { envio } = itemDe('anotacoes.txt');
    assert.equal(envio.estado, 'recusado');
    assert.equal(envio.motivo, textosConferencia.formatoRecusado);
    assert.deepEqual(nomesEnviados(), []);
  });

  test('deve mostrar o motivo quando o servidor recusa e seguir com a fila', async () => {
    fila.acrescentar(['um.mp4', 'dois.mp4', 'tres.mp4'].map((nome) => criarArquivo(nome)));
    const recusado = itemDe('um.mp4');
    await falhar(0, criarFalha('recusado', 'Formato não aceito.'));
    assert.equal(recusado.envio.estado, 'recusado');
    assert.equal(recusado.envio.motivo, 'Formato não aceito.');
    assert.equal(nomesEnviados().at(-1), 'tres.mp4');
  });

  test('deve tentar de novo depois de 5 segundos com o servidor cheio', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await falhar(0, criarFalha('cheio', 'Tente em instantes.'));
    assert.equal(itemDe('aula.mp4').envio.motivo, 'Tente em instantes.');
    mock.timers.tick(4999);
    assert.equal(servico.chamadas.length, 1);
    mock.timers.tick(1);
    assert.equal(servico.chamadas.length, 2);
  });

  test('deve dobrar a espera a cada falha do servidor e desistir na sexta', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    for (const [indice, espera] of [5000, 10000, 20000, 40000, 80000].entries()) {
      await falhar(indice, criarFalha('servidor'));
      mock.timers.tick(espera - 1);
      assert.equal(servico.chamadas.length, indice + 1, `antes de ${espera} ms`);
      mock.timers.tick(1);
      assert.equal(servico.chamadas.length, indice + 2, `depois de ${espera} ms`);
    }
    await falhar(5, criarFalha('servidor', 'Falha interna.'));
    assert.equal(itemDe('aula.mp4').envio.estado, 'conexao-caiu');
    assert.equal(itemDe('aula.mp4').envio.motivo, 'Falha interna.');
  });

  test('nao deve contar o servidor cheio como falha', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    for (let indice = 0; indice < 6; indice += 1) {
      await falhar(indice, criarFalha('cheio'));
      mock.timers.tick(5000);
    }
    assert.equal(servico.chamadas.length, 7);
    assert.equal(itemDe('aula.mp4').envio.repeticoes, 0);
  });

  test('deve seguir com os outros envios quando um esgota as repeticoes', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await esgotarRepeticoes();
    assert.equal(itemDe('aula.mp4').envio.estado, 'conexao-caiu');
    fila.acrescentar([criarArquivo('outra.mp4')]);
    assert.equal(nomesEnviados().at(-1), 'outra.mp4');
  });

  test('deve recomecar a contagem de falhas ao tentar de novo', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await esgotarRepeticoes();
    fila.tentarDeNovo(itemDe('aula.mp4'));
    await falhar(6, criarFalha('servidor'));
    assert.equal(itemDe('aula.mp4').envio.estado, 'aguardando-envio');
    mock.timers.tick(5000);
    assert.equal(servico.chamadas.length, 8);
  });

  test('deve segurar o resto da fila enquanto nao ha conexao', async () => {
    fila.acrescentar(['um.mp4', 'dois.mp4', 'tres.mp4'].map((nome) => criarArquivo(nome)));
    await falhar(0, criarFalha('conexao'));
    assert.equal(itemDe('um.mp4').envio.motivo, textosPagina.continuaComConexao);
    assert.equal(itemDe('tres.mp4').envio.motivo, textosPagina.continuaComConexao);
    assert.equal(servico.chamadas.length, 2);
    fila.avisarConexao();
    assert.deepEqual(nomesEnviados(), ['um.mp4', 'dois.mp4', 'um.mp4']);
  });

  const derrubarConexao = async (indice) => {
    await falhar(indice, criarFalha('conexao'));
    fila.avisarConexao();
  };

  test('deve retomar sozinho, com o mesmo codigo, o envio que caiu', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await derrubarConexao(0);
    const [primeira, segunda] = servico.chamadas;
    assert.match(primeira.codigo, /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/);
    assert.equal(segunda.codigo, primeira.codigo);
    await concluir(1);
    assert.equal(itemDe('aula.mp4').video.id, 'aula.mp4');
  });

  test('deve desistir na quarta queda e recomecar a contagem ao tentar de novo', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    for (const indice of [0, 1, 2]) await derrubarConexao(indice);
    assert.equal(servico.chamadas.length, 4);
    await derrubarConexao(3);
    assert.equal(itemDe('aula.mp4').envio.estado, 'conexao-caiu');
    assert.equal(itemDe('aula.mp4').envio.motivo, textosPagina.conexaoCaiu);
    assert.equal(itens.quantidadeNaoEnviados(), 1);
    fila.tentarDeNovo(itemDe('aula.mp4'));
    await derrubarConexao(4);
    assert.equal(servico.chamadas.length, 6);
  });

  test('deve continuar, depois de entrar de novo, o envio que caiu com a sessao terminada', async () => {
    fila.acrescentar(['um.mp4', 'dois.mp4'].map((nome) => criarArquivo(nome)));
    await falhar(0, criarFalha('sessao'));
    await falhar(1, criarFalha('conexao'));
    assert.equal(itemDe('dois.mp4').envio.motivo, textosPagina.continuaAoEntrar);
    fila.continuar();
    assert.deepEqual(nomesEnviados().slice(2).sort(), ['dois.mp4', 'um.mp4']);
  });

  test('nao deve repetir o envio que a lista mostrou como recebido durante a espera', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await falhar(0, criarFalha('servidor'));
    itens.juntarVideos([{ id: '1', codigoEnvio: servico.chamadas[0].codigo, recebidoEm: '2026-12-01', status: 'RECEBIDO' }]);
    mock.timers.runAll();
    assert.equal(servico.chamadas.length, 1);
  });

  test('deve parar a fila quando a sessao termina e continuar depois de entrar', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await falhar(0, criarFalha('sessao'));
    assert.equal(aoTerminarSessao.mock.callCount(), 1);
    assert.equal(itemDe('aula.mp4').envio.motivo, textosPagina.continuaAoEntrar);
    fila.avisarConexao();
    assert.equal(servico.chamadas.length, 1);
    fila.continuar();
    assert.equal(servico.chamadas.length, 2);
  });

  test('nao deve voltar a enviar com a conexao de volta e a sessao ainda terminada', async () => {
    fila.acrescentar(['um.mp4', 'dois.mp4', 'tres.mp4'].map((nome) => criarArquivo(nome)));
    await falhar(0, criarFalha('conexao'));
    fila.pausar();
    fila.avisarConexao();
    assert.equal(servico.chamadas.length, 2);
  });

  test('deve devolver para a fila o envio que tinha falhado, ao pausar', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await falhar(0, criarFalha('conexao'));
    fila.pausar();
    assert.equal(itemDe('aula.mp4').envio.estado, 'aguardando-envio');
  });

  test('deve recomecar a contagem de quedas ao pausar', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    for (const indice of [0, 1, 2, 3]) await derrubarConexao(indice);
    fila.pausar();
    fila.continuar();
    await derrubarConexao(4);
    assert.equal(servico.chamadas.length, 6);
  });

  test('deve manter a contagem de falhas quando o servidor cheio aparece no meio', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await falhar(0, criarFalha('servidor'));
    mock.timers.runAll();
    await falhar(1, criarFalha('cheio'));
    assert.equal(itemDe('aula.mp4').envio.repeticoes, 1);
  });

  test('deve reenviar quando a pessoa pede para tentar de novo', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await falhar(0, criarFalha('conexao'));
    fila.tentarDeNovo(itemDe('aula.mp4'));
    assert.equal(servico.chamadas.length, 1);
    fila.avisarConexao();
    assert.equal(servico.chamadas.length, 2);
  });

  test('deve abortar o envio cancelado sem trata-lo como falha', async () => {
    fila.acrescentar(['um.mp4', 'dois.mp4', 'tres.mp4'].map((nome) => criarArquivo(nome)));
    const cancelado = itemDe('um.mp4');
    fila.interromper(cancelado);
    await esperarRespostas();
    assert.equal(servico.chamadas[0].sinal.aborted, true);
    assert.equal(cancelado.envio.estado, 'cancelado');
    assert.equal(nomesEnviados().at(-1), 'tres.mp4');
  });

  test('nao deve repetir um envio cancelado durante a espera', async () => {
    fila.acrescentar([criarArquivo('aula.mp4')]);
    await falhar(0, criarFalha('servidor'));
    fila.interromperTodos();
    mock.timers.tick(5000);
    assert.equal(servico.chamadas.length, 1);
  });
});
