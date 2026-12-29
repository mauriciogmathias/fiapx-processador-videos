import assert from 'node:assert/strict';
import { beforeEach, describe, test } from 'node:test';
import { criarItens } from '../../pagina/scripts/regras/itens.js';

const criarVideo = (id, recebidoEm, mudancas = {}) => ({
  id,
  recebidoEm,
  nomeArquivo: `${id}.mp4`,
  tamanhoBytes: 10,
  status: 'RECEBIDO',
  ...mudancas,
});

const criarEnvio = (chave, estado) => ({
  chave,
  envio: { estado, nomeArquivo: `${chave}.mp4`, tamanhoBytes: 10 },
});

describe('itens da lista', () => {
  let itens;
  beforeEach(() => {
    itens = criarItens();
  });

  test('deve separar a lista que ainda nao chegou da lista vazia', () => {
    assert.equal(itens.estaoCarregados(), false);
    itens.juntarVideos([]);
    assert.equal(itens.estaoCarregados(), true);
    assert.equal(itens.estaoVazios(), true);
  });

  test('deve ordenar os videos do mais recente para o mais antigo', () => {
    const { acrescentados } = itens.juntarVideos([criarVideo('antigo', '2026-12-01'), criarVideo('recente', '2026-12-03')]);
    assert.deepEqual(
      acrescentados.map(({ item, posicao }) => [item.chave, posicao]),
      [['recente', 0], ['antigo', 1]],
    );
  });

  test('deve encaixar um video novo entre os que ja estao na lista', () => {
    itens.juntarVideos([criarVideo('antigo', '2026-12-01'), criarVideo('recente', '2026-12-03')]);
    const { acrescentados } = itens.juntarVideos([criarVideo('do-meio', '2026-12-02')]);
    assert.equal(acrescentados[0].posicao, 1);
  });

  test('deve atualizar o video conhecido sem trocar o item nem a chave', () => {
    itens.acrescentarNoTopo([{ chave: 'chave-do-envio', video: criarVideo('video', '2026-12-01') }]);
    const item = itens.buscar('chave-do-envio');
    const { atualizados, acrescentados } = itens.juntarVideos([criarVideo('video', '2026-12-01', { status: 'CONCLUIDO' })]);
    assert.equal(atualizados[0], item);
    assert.equal(item.video.status, 'CONCLUIDO');
    assert.deepEqual(acrescentados, []);
  });

  test('deve manter o prazo encerrado mesmo que a lista chegue atrasada', () => {
    itens.juntarVideos([criarVideo('video', '2026-12-01')]);
    const item = itens.buscar('video');
    item.video = { ...item.video, arquivoExpirado: true, textoPrazo: 'O prazo terminou.' };
    itens.juntarVideos([criarVideo('video', '2026-12-01', { arquivoExpirado: false })]);
    assert.equal(item.video.arquivoExpirado, true);
  });

  test('nao deve repetir o video que o servidor lista antes de responder ao envio', () => {
    itens.acrescentarNoTopo([criarEnvio('codigo', 'enviando')]);
    const { atualizados, acrescentados } = itens.juntarVideos([criarVideo('video', '2026-12-01', { codigoEnvio: 'codigo' })]);
    assert.deepEqual([atualizados, acrescentados], [[], []]);
    assert.equal(itens.buscar('codigo').envio.estado, 'enviando');
  });

  test('deve trocar pelo video o envio que chegou ao servidor sem a pagina receber a resposta', () => {
    for (const estado of ['aguardando-envio', 'conexao-caiu']) {
      itens.esvaziar();
      itens.acrescentarNoTopo([criarEnvio('codigo', estado)]);
      const item = itens.buscar('codigo');
      const { atualizados, acrescentados } = itens.juntarVideos([criarVideo('video', '2026-12-01', { codigoEnvio: 'codigo' })]);
      assert.deepEqual([atualizados, acrescentados], [[item], []], estado);
      assert.equal(item.envio, undefined);
      assert.equal(item.video.id, 'video');
    }
  });

  test('deve mostrar os dois videos quando ha outro com o mesmo nome e tamanho', () => {
    itens.acrescentarNoTopo([criarEnvio('aula', 'enviando')]);
    assert.equal(itens.juntarVideos([criarVideo('aula', '2026-12-01', { codigoEnvio: 'outro' })]).acrescentados.length, 1);
  });

  test('deve reconhecer os envios pendentes, os que falharam e os videos em andamento', () => {
    itens.acrescentarNoTopo(
      ['aguardando-envio', 'enviando', 'recusado', 'conexao-caiu', 'cancelado'].map((estado) => criarEnvio(estado, estado)),
    );
    const chaves = (lista) => lista.map(({ chave }) => chave);
    assert.deepEqual(chaves(itens.enviosPendentes()), ['aguardando-envio', 'enviando']);
    assert.deepEqual(chaves(itens.enviosQueFalharam()), ['conexao-caiu']);
    assert.equal(itens.quantidadeNaoEnviados(), 3);
    assert.equal(itens.temVideoEmAndamento(), false);
    const andamentos = { RECEBIDO: true, PROCESSANDO: true, CONCLUIDO: false, ERRO: false };
    for (const [status, emAndamento] of Object.entries(andamentos)) {
      itens.juntarVideos([criarVideo('video', '2026-12-01', { status })]);
      assert.equal(itens.temVideoEmAndamento(), emAndamento, status);
    }
  });

  test('deve consultar a lista so enquanto algo pode mudar', () => {
    const precisa = (mudancas) => itens.precisamDeConsulta({ falhou: false, abaEscondida: false, ...mudancas });
    assert.equal(precisa(), true, 'antes da primeira resposta');
    itens.juntarVideos([criarVideo('video', '2026-12-01', { status: 'CONCLUIDO' })]);
    assert.equal(precisa(), false, 'com tudo concluido');
    assert.equal(precisa({ falhou: true }), true, 'depois de uma falha');
    itens.juntarVideos([criarVideo('outro', '2026-12-02')]);
    assert.equal(precisa(), true, 'com video em andamento');
  });

  test('deve consultar com a aba escondida so quando ha envio pendente', () => {
    itens.juntarVideos([criarVideo('video', '2026-12-01')]);
    assert.equal(itens.precisamDeConsulta({ falhou: true, abaEscondida: true }), false);
    itens.acrescentarNoTopo([criarEnvio('codigo', 'aguardando-envio')]);
    assert.equal(itens.precisamDeConsulta({ falhou: false, abaEscondida: true }), true);
  });

  test('deve remover um item e esvaziar a lista', () => {
    itens.juntarVideos([criarVideo('um', '2026-12-01'), criarVideo('dois', '2026-12-02')]);
    itens.remover('um');
    assert.equal(itens.buscar('um'), undefined);
    assert.ok(itens.buscar('dois'));
    itens.esvaziar();
    assert.equal(itens.estaoVazios(), true);
    assert.equal(itens.estaoCarregados(), false);
  });
});
