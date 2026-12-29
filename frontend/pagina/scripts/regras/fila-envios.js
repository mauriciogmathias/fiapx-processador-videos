import { criarCodigoEnvio } from './codigo-envio.js';
import { conferirArquivo } from './conferencias.js';
import { textosPagina } from './textos.js';

const ENVIOS_AO_MESMO_TEMPO = 2;
const ESPERA_PARA_REPETIR = 5000;
/* A espera dobra a cada falha do servidor: 5, 10, 20, 40 e 80 segundos, uns 2 minutos e meio ao todo. */
const REPETICOES_APOS_FALHA = 5;
/* Cada queda recomeca o envio do zero, e uma recusa do servidor no meio de um arquivo grande tambem parece queda. */
const REPETICOES_APOS_QUEDA = 3;

function criarItemDeEnvio(arquivo) {
  const motivo = conferirArquivo(arquivo);
  return {
    chave: criarCodigoEnvio(),
    envio: {
      arquivo,
      nomeArquivo: arquivo.name,
      tamanhoBytes: arquivo.size,
      enviadoBytes: 0,
      estado: motivo ? 'recusado' : 'aguardando-envio',
      motivo,
      repeticoes: 0,
      quedas: 0,
    },
  };
}

function interromper(item) {
  clearTimeout(item.envio.repetirEm);
  item.envio.controle?.abort();
  item.envio.estado = 'cancelado';
}

/*
 * Envia os arquivos escolhidos, dois por vez, e decide o que fazer em cada falha.
 * "aoAcrescentar" e "aoMudar" avisam a tela, "aoReceber" diz que o servidor aceitou um video e
 * "aoTerminarSessao", que ele recusou o token.
 */
export function criarFilaEnvios({ itens, servico, aoAcrescentar, aoMudar, aoReceber, aoTerminarSessao }) {
  let pausada = false;
  let semConexao = false;

  function mudarEnvio(item, mudancas) {
    Object.assign(item.envio, mudancas);
    aoMudar(item);
  }

  function voltarParaFila(item, motivo, mudancas) {
    mudarEnvio(item, { estado: 'aguardando-envio', enviadoBytes: 0, motivo, repetirEm: 0, ...mudancas });
  }

  function repetirDepois(item, motivo, espera, mudancas) {
    const repetirEm = setTimeout(() => {
      /* Durante a espera, a lista pode mostrar que o video ja tinha chegado. */
      if (item.envio) item.envio.repetirEm = 0;
      enviarProximos();
    }, espera);
    voltarParaFila(item, motivo, { repetirEm, ...mudancas });
  }

  /* Os com "repetirEm" ja tem hora marcada para tentar de novo. */
  const enviosProntos = () =>
    itens.enviosPendentes().filter(({ envio }) => envio.estado === 'aguardando-envio' && !envio.repetirEm);

  const enviosEmCurso = () => itens.enviosPendentes().filter(({ envio }) => envio.estado === 'enviando');

  function enviarProximos() {
    if (pausada) return;
    if (semConexao) {
      esperarConexao();
      return;
    }
    const livres = ENVIOS_AO_MESMO_TEMPO - enviosEmCurso().length;
    const proximos = enviosProntos().reverse().slice(0, livres);
    proximos.forEach((item) => void enviar(item));
  }

  async function enviar(item) {
    const { envio } = item;
    const controle = new AbortController();
    mudarEnvio(item, { estado: 'enviando', enviadoBytes: 0, motivo: '', controle });
    try {
      const video = await servico.enviarVideo({
        codigo: item.chave,
        arquivo: envio.arquivo,
        sinal: controle.signal,
        aoAvancar: (enviadoBytes) => mudarEnvio(item, { enviadoBytes }),
      });
      delete item.envio;
      item.video = video;
      aoMudar(item);
      aoReceber();
    } catch (erro) {
      if (!controle.signal.aborted) tratarFalha(item, erro);
    }
    enviarProximos();
  }

  function tratarFalha(item, erro) {
    const { repeticoes, quedas } = item.envio;
    if (erro.codigo === 'sessao') {
      voltarParaFila(item, textosPagina.continuaAoEntrar);
      pausada = true;
      aoTerminarSessao();
    } else if (erro.codigo === 'cheio') {
      repetirDepois(item, erro.message, ESPERA_PARA_REPETIR);
    } else if (erro.codigo === 'servidor' && repeticoes < REPETICOES_APOS_FALHA) {
      repetirDepois(item, textosPagina.servidorFalhou, ESPERA_PARA_REPETIR * 2 ** repeticoes, { repeticoes: repeticoes + 1 });
    } else if (erro.codigo === 'recusado') {
      mudarEnvio(item, { estado: 'recusado', motivo: erro.message });
    } else if (erro.codigo === 'conexao' && pausada) {
      voltarParaFila(item, textosPagina.continuaAoEntrar);
    } else if (erro.codigo === 'conexao' && quedas < REPETICOES_APOS_QUEDA) {
      voltarParaFila(item, textosPagina.continuaComConexao, { quedas: quedas + 1 });
      esperarConexao();
    } else {
      mudarEnvio(item, { estado: 'conexao-caiu', motivo: erro.message || textosPagina.conexaoCaiu });
      if (erro.codigo !== 'servidor') esperarConexao();
    }
  }

  /* Sem esta espera, uma queda curta faria a fila inteira falhar, um envio atras do outro. */
  function esperarConexao() {
    semConexao = true;
    enviosProntos().forEach((item) => mudarEnvio(item, { motivo: textosPagina.continuaComConexao }));
  }

  function continuar() {
    pausada = false;
    semConexao = false;
    enviosProntos().forEach((item) => mudarEnvio(item, { motivo: '' }));
    enviarProximos();
  }

  return {
    enviarProximos,
    interromper,
    continuar,

    acrescentar(arquivos) {
      /* O ultimo escolhido fica no topo; o primeiro escolhido e o primeiro a ser enviado. */
      const novos = [...arquivos].map(criarItemDeEnvio).reverse();
      itens.acrescentarNoTopo(novos);
      aoAcrescentar(novos);
      enviarProximos();
    },

    avisarConexao() {
      if (semConexao && !pausada) continuar();
    },

    tentarDeNovo(item) {
      voltarParaFila(item, '', { repeticoes: 0, quedas: 0 });
      enviarProximos();
    },

    interromperTodos() {
      itens.enviosPendentes().forEach(interromper);
    },

    /* Os que falharam voltam para a fila: a sessao nova esvazia a lista, e eles sumiriam sem aviso. */
    pausar() {
      pausada = true;
      itens.enviosQueFalharam().forEach((item) => {
        voltarParaFila(item, textosPagina.continuaAoEntrar, { repeticoes: 0, quedas: 0 });
      });
    },
  };
}
