import { textosConferencia, textosPagina } from './textos.js';
import { acrescentarNoTopo, desenharItem, enviosPendentes, enviosQueFalharam } from './lista-videos.js';

const ENVIOS_AO_MESMO_TEMPO = 2;
const TAMANHO_MAXIMO = 500 * 1024 * 1024;
const ESPERA_PARA_REPETIR = 5000;
/* A espera dobra a cada falha do servidor: 5, 10, 20, 40 e 80 segundos, uns 2 minutos e meio ao todo. */
const REPETICOES_APOS_FALHA = 5;
const FORMATOS = ['.mp4', '.avi', '.mov', '.mkv', '.wmv', '.flv', '.webm'];

let servico;
let aoTerminarSessao;
let aoReceber;
let pausado = false;
let semConexao = false;

export function iniciarEnvios(opcoes) {
  ({ servico, aoTerminarSessao, aoReceber } = opcoes);
}

function motivoRecusa(arquivo) {
  const nome = arquivo.name.toLowerCase();
  if (!FORMATOS.some((formato) => nome.endsWith(formato))) return textosConferencia.formatoRecusado;
  if (arquivo.size > TAMANHO_MAXIMO) return textosConferencia.muitoGrande;
  return '';
}

export function acrescentarArquivos(arquivos) {
  const novos = [...arquivos].map((arquivo) => {
    const motivo = motivoRecusa(arquivo);
    const estado = motivo ? 'recusado' : 'aguardando-envio';
    return {
      chave: crypto.randomUUID(),
      envio: {
        arquivo,
        nomeArquivo: arquivo.name,
        tamanhoBytes: arquivo.size,
        enviadoBytes: 0,
        estado,
        motivo,
        repeticoes: 0,
      },
    };
  });
  /* O ultimo escolhido fica no topo; o primeiro escolhido e o primeiro a ser enviado. */
  acrescentarNoTopo(novos.reverse());
  enviarProximos();
}

function mudarEnvio(item, mudancas) {
  Object.assign(item.envio, mudancas);
  desenharItem(item);
}

function voltarParaFila(item, motivo, { repetirEm = 0, repeticoes = 0 } = {}) {
  mudarEnvio(item, { estado: 'aguardando-envio', enviadoBytes: 0, motivo, repetirEm, repeticoes });
}

function repetirDepois(item, motivo, espera, repeticoes) {
  const repetirEm = setTimeout(() => {
    item.envio.repetirEm = 0;
    enviarProximos();
  }, espera);
  voltarParaFila(item, motivo, { repetirEm, repeticoes });
}

/* Os com "repetirEm" ja tem hora marcada para tentar de novo. */
const enviosProntos = () =>
  enviosPendentes().filter(({ envio }) => envio.estado === 'aguardando-envio' && !envio.repetirEm);

function enviarProximos() {
  if (pausado) return;
  if (semConexao) {
    esperarConexao();
    return;
  }
  let livres = ENVIOS_AO_MESMO_TEMPO - enviosPendentes().filter(({ envio }) => envio.estado === 'enviando').length;
  for (const item of enviosProntos().reverse()) {
    if (livres-- <= 0) break;
    void enviar(item);
  }
}

async function enviar(item) {
  const { envio } = item;
  const controle = new AbortController();
  mudarEnvio(item, { estado: 'enviando', enviadoBytes: 0, motivo: '', controle });
  try {
    const video = await servico.enviarVideo({
      arquivo: envio.arquivo,
      sinal: controle.signal,
      aoAvancar: (enviadoBytes) => mudarEnvio(item, { enviadoBytes }),
    });
    delete item.envio;
    item.video = video;
    desenharItem(item);
    aoReceber();
  } catch (erro) {
    if (!controle.signal.aborted) tratarFalha(item, erro);
  }
  enviarProximos();
}

function tratarFalha(item, erro) {
  const { repeticoes } = item.envio;
  if (erro.codigo === 'sessao') {
    voltarParaFila(item, textosPagina.continuaAoEntrar);
    pausado = true;
    aoTerminarSessao();
  } else if (erro.codigo === 'cheio') {
    repetirDepois(item, erro.message, ESPERA_PARA_REPETIR);
  } else if (erro.codigo === 'servidor' && repeticoes < REPETICOES_APOS_FALHA) {
    repetirDepois(item, textosPagina.servidorFalhou, ESPERA_PARA_REPETIR * 2 ** repeticoes, repeticoes + 1);
  } else if (erro.codigo === 'recusado') {
    mudarEnvio(item, { estado: 'recusado', motivo: erro.message });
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

export function avisarConexao() {
  if (semConexao && !pausado) continuarEnvios();
}

export function tentarDeNovo(item) {
  voltarParaFila(item, '');
  enviarProximos();
}

export function interromper(item) {
  clearTimeout(item.envio.repetirEm);
  item.envio.controle?.abort();
  item.envio.estado = 'cancelado';
}

export function interromperTodos() {
  enviosPendentes().forEach(interromper);
}

/* Os que falharam voltam para a fila: a sessao nova esvazia a lista, e eles sumiriam sem aviso. */
export function pausarEnvios() {
  pausado = true;
  enviosQueFalharam().forEach((item) => voltarParaFila(item, textosPagina.continuaAoEntrar));
}

export function continuarEnvios() {
  pausado = false;
  semConexao = false;
  enviosProntos().forEach((item) => mudarEnvio(item, { motivo: '' }));
  enviarProximos();
}

export { enviarProximos };
