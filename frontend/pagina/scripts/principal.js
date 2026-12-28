import { criarFilaEnvios } from './regras/fila-envios.js';
import { criarItens } from './regras/itens.js';
import { textosPagina } from './regras/textos.js';
import * as servico from './servico.js';
import { abrirSeletor, iniciarAreaEnvio } from './tela/area-envio.js';
import { estaOcupado, liberar, ocupar } from './tela/botoes.js';
import { iniciarCampos } from './tela/campos.js';
import { confirmarSaida, iniciarDialogos, pedirSenhaDeNovo } from './tela/dialogos.js';
import { avisarEmEntrar, iniciarEntrada, limparEntradas } from './tela/entrada.js';
import {
  avisarFalha,
  desenharItem,
  desenharNoTopo,
  esvaziarLista,
  iniciarLista,
  receberVideos,
  removerItem,
} from './tela/lista-videos.js';
import { mostrarTela, telaAtual } from './tela/telas.js';

const INTERVALO_DA_LISTA = 5000;
const telasDeEntrada = new Set(['entrar', 'criar-conta', 'esqueci-senha']);

const itens = criarItens();
const fila = criarFilaEnvios({
  itens,
  servico,
  aoAcrescentar: desenharNoTopo,
  aoMudar: desenharItem,
  aoReceber: atualizarLista,
  aoTerminarSessao: terminarSessao,
});

let sessao = null;
let tratandoSessao = false;
let proximaAtualizacao = 0;
let buscando = false;

const codigoDoLink = () => /^#\/nova-senha\/(.+)$/.exec(location.hash)?.[1];

function seguirEndereco() {
  if (codigoDoLink() && itens.enviosPendentes().length === 0) {
    limparEntradas();
    mostrarTela('senha-nova');
    return;
  }
  if (sessao) {
    mostrarTela('videos');
    return;
  }
  const tela = location.hash.replace('#/', '');
  mostrarTela(telasDeEntrada.has(tela) ? tela : 'entrar');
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
    fila.avisarConexao();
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
  if (sessao && (repetir || !itens.estaoCarregados() || itens.temVideoEmAndamento() || itens.enviosPendentes().length)) {
    clearTimeout(proximaAtualizacao);
    proximaAtualizacao = setTimeout(atualizarLista, INTERVALO_DA_LISTA);
  }
}

function comecarSessao(novaSessao) {
  sessao = novaSessao;
  document.querySelector('[data-nome-usuario]').lastChild.textContent = sessao.nomeUsuario;
  limparEntradas();
  esvaziarLista();
  fila.continuar();
  mudarEndereco('#/videos');
  void atualizarLista();
}

function encerrarSessao() {
  fila.interromperTodos();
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
  fila.pausar();
  const quantidade = itens.enviosPendentes().length;
  if (quantidade) {
    const entrou = await pedirSenhaDeNovo({ nomeUsuario: sessao.nomeUsuario, quantidade, entrar: servico.entrar });
    tratandoSessao = false;
    if (entrou) {
      fila.continuar();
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
  const quantidade = itens.enviosPendentes().length;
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
    fila.interromper(item);
    removerItem(item.chave);
    fila.enviarProximos();
  },
  remover: (item) => removerItem(item.chave),
  'tentar-de-novo': (item) => {
    fila.tentarDeNovo(item);
    /* Sem conexao, e a lista que percebe a volta e libera a fila. */
    void atualizarLista();
  },
  'enviar-outro-video': abrirSeletor,
  baixar,
};

iniciarCampos();
iniciarDialogos();
iniciarEntrada({ servico, aoEntrar: comecarSessao, aoTrocarSenha: encerrarSessao, codigoDoLink });
iniciarLista({ itens, aoAgir: (acao, item, botao) => acoesDaLista[acao](item, botao) });
iniciarAreaEnvio({
  podeReceber: () => telaAtual() === 'videos' && !document.querySelector('dialog[open]'),
  aoEscolher: (arquivos) => {
    fila.acrescentar(arquivos);
    void atualizarLista();
  },
});
document.querySelector('[data-acao="sair"]').addEventListener('click', sair);
document.querySelectorAll('.formulario-caminhos a').forEach((caminho) => {
  caminho.addEventListener('click', limparEntradas);
});
window.addEventListener('hashchange', seguirEndereco);
window.addEventListener('beforeunload', (evento) => {
  if (itens.enviosPendentes().length) evento.preventDefault();
});
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) void atualizarLista();
});

const sessaoGuardada = servico.retomarSessao();
if (sessaoGuardada && !codigoDoLink()) comecarSessao(sessaoGuardada);
else seguirEndereco();
