import { textoManterAberta, textosPagina } from '../regras/textos.js';
import { anunciar } from './anuncios.js';
import { limparAviso, mostrarAviso } from './avisos.js';
import { atualizarLinha, criarLinha } from './linha-video.js';

const lista = document.querySelector('[data-lista-videos]');
const vazia = document.querySelector('[data-lista-vazia]');
const carregando = document.querySelector('[data-lista-carregando]');
const orientacao = document.querySelector('[data-orientacao]');
const areaEnvio = document.querySelector('[data-area-envio]');
const regiaoAviso = document.querySelector('[data-aviso-lista]');

const ESTADOS_ANUNCIADOS = new Set(['recusado', 'conexao-caiu', 'recebido', 'concluido', 'erro']);

let itens;
const linhas = new Map();

export function iniciarLista({ itens: itensDaPagina, aoAgir }) {
  itens = itensDaPagina;
  lista.addEventListener('click', (evento) => {
    const botao = evento.target.closest('button[data-acao]');
    if (!botao) return;
    aoAgir(botao.dataset.acao, itens.buscar(botao.closest('.linha-video').dataset.chave), botao);
  });
}

function desenharOrientacao() {
  const pendentes = itens.quantidadeNaoEnviados();
  const livre = pendentes === 0 && itens.temVideoEmAndamento();
  orientacao.hidden = !pendentes && !livre;
  orientacao.classList.toggle('orientacao-livre', livre);
  const texto = pendentes ? textoManterAberta(pendentes) : textosPagina.podeFechar;
  if (!orientacao.hidden && orientacao.textContent !== texto) orientacao.textContent = texto;
}

export function desenharItem(item) {
  const linha = linhas.get(item.chave);
  if (!linha) return;
  const mudanca = atualizarLinha(linha, item);
  if (mudanca && ESTADOS_ANUNCIADOS.has(mudanca.estado)) {
    anunciar(`${mudanca.nome}: ${mudanca.titulo}. ${mudanca.detalhe}`);
  }
  desenharOrientacao();
}

function desenharMoldura() {
  const semVideos = itens.estaoCarregados() && itens.estaoVazios();
  carregando.hidden = itens.estaoCarregados();
  vazia.hidden = !semVideos;
  areaEnvio.classList.toggle('area-envio-grande', semVideos);
  desenharOrientacao();
}

function acrescentarLinha(item, posicao) {
  const linha = criarLinha(item.chave);
  linhas.set(item.chave, linha);
  atualizarLinha(linha, item);
  lista.insertBefore(linha, lista.children[posicao] ?? null);
}

export function desenharNoTopo(novos) {
  novos.forEach(acrescentarLinha);
  desenharMoldura();
}

export function removerItem(chave) {
  const linha = linhas.get(chave);
  const vizinha = linha.nextElementSibling ?? linha.previousElementSibling;
  itens.remover(chave);
  linhas.delete(chave);
  linha.remove();
  desenharMoldura();
  /* A linha, e nao o botao dela: um segundo Enter cancelaria tambem o video vizinho. */
  if (vizinha) vizinha.tabIndex = -1;
  const destino = vizinha ?? document.querySelector('[data-acao="escolher-videos"]');
  destino.focus({ preventScroll: true });
}

export function receberVideos(videos) {
  const { atualizados, acrescentados } = itens.juntarVideos(videos);
  atualizados.forEach(desenharItem);
  acrescentados.forEach(({ item, posicao }) => acrescentarLinha(item, posicao));
  limparAviso(regiaoAviso);
  desenharMoldura();
}

export function avisarFalha(texto) {
  const textoAviso = texto || textosPagina.semConexao;
  if (regiaoAviso.textContent !== textoAviso) mostrarAviso(regiaoAviso, 'erro', textoAviso);
}

export function esvaziarLista() {
  itens.esvaziar();
  linhas.clear();
  lista.replaceChildren();
  limparAviso(regiaoAviso);
  desenharMoldura();
}
