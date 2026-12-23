import * as servico from './servico.js';
import { abrirSeletor, iniciarAreaEnvio } from './area-envio.js';
import { estaOcupado, liberar, ocupar } from './botoes.js';
import { iniciarCampos } from './campos.js';
import { confirmarSaida, iniciarDialogos, pedirSenhaDeNovo } from './dialogos.js';
import { avisarEmEntrar, iniciarEntrada, limparEntradas } from './entrada.js';
import {
  acrescentarArquivos,
  avisarConexao,
  continuarEnvios,
  enviarProximos,
  iniciarEnvios,
  interromper,
  interromperTodos,
  pausarEnvios,
  tentarDeNovo,
} from './envios.js';
import {
  aoAgirNaLista,
  avisarFalha,
  desenharItem,
  enviosPendentes,
  esvaziarLista,
  listaCarregada,
  receberVideos,
  removerItem,
  temVideoEmAndamento,
} from './lista-videos.js';
import { mostrarTela, telaAtual } from './telas.js';
import { textosPagina } from './textos.js';

const INTERVALO_DA_LISTA = 5000;
const telasDeEntrada = ['entrar', 'criar-conta', 'esqueci-senha'];

let sessao = null;
let tratandoSessao = false;
let proximaAtualizacao = 0;
let buscando = false;

const codigoDoLink = () => location.hash.match(/^#\/nova-senha\/(.+)$/)?.[1];

function seguirEndereco() {
  if (codigoDoLink() && enviosPendentes().length === 0) {
    limparEntradas();
    mostrarTela('senha-nova');
    return;
  }
  if (sessao) {
    mostrarTela('videos');
    return;
  }
  const tela = location.hash.replace('#/', '');
  mostrarTela(telasDeEntrada.includes(tela) ? tela : 'entrar');
}

function mudarEndereco(endereco) {
  history.replaceState(null, '', endereco);
  seguirEndereco();
}

async function atualizarLista() {
  clearTimeout(proximaAtualizacao);
  if (!sessao || buscando || tratandoSessao) return;
  buscando = true;
  const sessaoDaBusca = sessao;
  let repetir = false;
  try {
    const videos = await servico.listarVideos();
    if (sessao === sessaoDaBusca) receberVideos(videos);
    avisarConexao();
  } catch (erro) {
    if (erro.codigo === 'sessao') {
      void terminarSessao();
    } else {
      avisarFalha(erro.message);
      repetir = true;
    }
  } finally {
    buscando = false;
  }
  if (sessao && (repetir || !listaCarregada() || temVideoEmAndamento() || enviosPendentes().length)) {
    clearTimeout(proximaAtualizacao);
    proximaAtualizacao = setTimeout(atualizarLista, INTERVALO_DA_LISTA);
  }
}

function comecarSessao(novaSessao) {
  sessao = novaSessao;
  document.querySelector('[data-nome-usuario]').lastChild.textContent = sessao.nomeUsuario;
  limparEntradas();
  esvaziarLista();
  continuarEnvios();
  mudarEndereco('#/videos');
  void atualizarLista();
}

function encerrarSessao() {
  interromperTodos();
  clearTimeout(proximaAtualizacao);
  sessao = null;
  servico.sair();
  esvaziarLista();
  limparEntradas();
  mudarEndereco('#/entrar');
}

async function terminarSessao() {
  if (tratandoSessao || !sessao) return;
  tratandoSessao = true;
  pausarEnvios();
  const quantidade = enviosPendentes().length;
  if (quantidade) {
    const entrou = await pedirSenhaDeNovo({ nomeUsuario: sessao.nomeUsuario, quantidade, entrar: servico.entrar });
    tratandoSessao = false;
    if (entrou) {
      continuarEnvios();
      void atualizarLista();
    } else {
      encerrarSessao();
    }
    return;
  }
  tratandoSessao = false;
  encerrarSessao();
  avisarEmEntrar('informacao', textosPagina.sessaoTerminada);
}

async function sair() {
  const quantidade = enviosPendentes().length;
  if (quantidade && !(await confirmarSaida(quantidade))) return;
  encerrarSessao();
}

async function baixar(item, botao) {
  if (estaOcupado(botao)) return;
  ocupar(botao, 'Preparando…');
  try {
    await servico.baixarZip({ id: item.video.id });
  } catch (erro) {
    if (erro.codigo === 'sessao') {
      void terminarSessao();
    } else if (erro.codigo === 'zip-vencido') {
      item.video = { ...item.video, arquivoExpirado: true, textoPrazo: erro.message };
      desenharItem(item);
    } else {
      /* A lista atualizada limpa o aviso, por isso ele vem depois. */
      await atualizarLista();
      if (sessao) avisarFalha(erro.message);
    }
  } finally {
    liberar(botao);
  }
}

const acoesDaLista = {
  cancelar: (item) => {
    interromper(item);
    removerItem(item.chave);
    enviarProximos();
  },
  remover: (item) => removerItem(item.chave),
  'tentar-de-novo': (item) => {
    tentarDeNovo(item);
    /* Sem conexao, e a lista que percebe a volta e libera a fila. */
    void atualizarLista();
  },
  'enviar-outro-video': abrirSeletor,
  baixar,
};

iniciarCampos();
iniciarDialogos();
iniciarEntrada({ servico, aoEntrar: comecarSessao, aoTrocarSenha: encerrarSessao, codigoDoLink });
iniciarEnvios({ servico, aoTerminarSessao: terminarSessao, aoReceber: atualizarLista });
iniciarAreaEnvio({
  podeReceber: () => telaAtual() === 'videos' && !document.querySelector('dialog[open]'),
  aoEscolher: (arquivos) => {
    acrescentarArquivos(arquivos);
    void atualizarLista();
  },
});
aoAgirNaLista((acao, item, botao) => acoesDaLista[acao](item, botao));
document.querySelector('[data-acao="sair"]').addEventListener('click', sair);
document.querySelectorAll('.formulario-caminhos a').forEach((caminho) => {
  caminho.addEventListener('click', limparEntradas);
});
window.addEventListener('hashchange', seguirEndereco);
window.addEventListener('beforeunload', (evento) => {
  if (enviosPendentes().length) evento.preventDefault();
});
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) void atualizarLista();
});

const sessaoGuardada = servico.retomarSessao();
if (sessaoGuardada && !codigoDoLink()) comecarSessao(sessaoGuardada);
else seguirEndereco();
