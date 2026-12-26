import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import { descreverItem } from '../../pagina/scripts/regras/descricao-item.js';

const MEGABYTE = 1024 * 1024;

const itemEnvio = (mudancas) => ({
  envio: { nomeArquivo: 'aula.mp4', tamanhoBytes: 96 * MEGABYTE, enviadoBytes: 0, motivo: '', ...mudancas },
});

const itemVideo = (mudancas) => ({
  video: {
    nomeArquivo: 'aula.mp4',
    tamanhoBytes: 96 * MEGABYTE,
    recebidoEm: new Date(2020, 0, 10, 14, 30).toISOString(),
    disponivelAte: new Date(2020, 0, 17, 14, 32).toISOString(),
    quantidadeFrames: 60,
    arquivoExpirado: false,
    ...mudancas,
  },
});

describe('descricao de um item da lista', () => {
  test('deve mostrar a porcentagem do envio arredondada para baixo', () => {
    const descricao = descreverItem(itemEnvio({ estado: 'enviando', enviadoBytes: 95.9 * MEGABYTE }));
    assert.equal(descricao.titulo, 'Enviando, 99%');
    assert.equal(descricao.detalhe, '96 de 96 MB');
    assert.equal(descricao.porcentagem, 99);
  });

  test('deve aceitar arquivo vazio sem dividir por zero', () => {
    const descricao = descreverItem(itemEnvio({ estado: 'enviando', tamanhoBytes: 0 }));
    assert.equal(descricao.porcentagem, 0);
  });

  test('deve trocar o tamanho pelo motivo da espera, quando houver', () => {
    assert.equal(descreverItem(itemEnvio({ estado: 'aguardando-envio' })).detalhe, '96 MB');
    const comMotivo = descreverItem(itemEnvio({ estado: 'aguardando-envio', motivo: 'Continua quando você entrar.' }));
    assert.equal(comMotivo.detalhe, 'Continua quando você entrar.');
  });

  test('deve dizer por que o arquivo nao foi enviado', () => {
    for (const estado of ['recusado', 'conexao-caiu']) {
      const descricao = descreverItem(itemEnvio({ estado, motivo: 'O motivo.' }));
      assert.deepEqual(descricao, { estado, nome: 'aula.mp4', titulo: 'Não enviado', detalhe: 'O motivo.' });
    }
  });

  test('deve traduzir cada status do servidor', () => {
    const esperados = [
      [{ status: 'RECEBIDO' }, 'recebido', 'Recebido', '96 MB, enviado 10/01/2020 às 14:30'],
      [{ status: 'PROCESSANDO' }, 'processando', 'Processando', '96 MB, enviado 10/01/2020 às 14:30'],
      [{ status: 'CONCLUIDO' }, 'concluido', 'Concluído, 60 imagens', 'Baixe até 17/01/2020 às 14:32'],
      [{ status: 'ERRO', mensagemErro: 'A mensagem.' }, 'erro', 'Erro', 'A mensagem.'],
    ];
    for (const [mudancas, estado, titulo, detalhe] of esperados) {
      assert.deepEqual(descreverItem(itemVideo(mudancas)), { estado, nome: 'aula.mp4', titulo, detalhe });
    }
  });

  test('deve avisar que o zip foi apagado depois do prazo', () => {
    const descricao = descreverItem(itemVideo({ status: 'CONCLUIDO', arquivoExpirado: true }));
    assert.equal(descricao.estado, 'prazo-encerrado');
    assert.equal(descricao.detalhe, '60 imagens, zip apagado em 17/01/2020');
  });

  test('deve usar o texto do servidor quando ele recusa o download pelo prazo', () => {
    const item = itemVideo({ status: 'CONCLUIDO', arquivoExpirado: true, textoPrazo: 'O prazo terminou.' });
    assert.equal(descreverItem(item).detalhe, '60 imagens. O prazo terminou.');
  });
});
