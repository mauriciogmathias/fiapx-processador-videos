import { anunciar } from './anuncios.js';
import { limparAviso, mostrarAviso } from './avisos.js';
import { atualizarLinha, criarLinha } from './linha-video.js';
import { textoManterAberta, textosPagina } from './textos.js';

const lista = document.querySelector('[data-lista-videos]');
const vazia = document.querySelector('[data-lista-vazia]');
const carregando = document.querySelector('[data-lista-carregando]');
const orientacao = document.querySelector('[data-orientacao]');
const areaEnvio = document.querySelector('[data-area-envio]');
const regiaoAviso = document.querySelector('[data-aviso-lista]');

const ESTADOS_ANUNCIADOS = ['recusado', 'conexao-caiu', 'recebido', 'concluido', 'erro'];

/* Itens do mais recente para o mais antigo. Cada um guarda a mesma "chave" do inicio ao fim. */
let itens = [];
let carregada = false;
const linhas = new Map();

export const enviosPendentes = () =>
  itens.filter(({ envio }) => envio && ['aguardando-envio', 'enviando'].includes(envio.estado));

export const enviosQueFalharam = () => itens.filter(({ envio }) => envio?.estado === 'conexao-caiu');

export const temVideoEmAndamento = () =>
  itens.some(({ video }) => video && ['RECEBIDO', 'PROCESSANDO'].includes(video.status));

export const buscarItem = (chave) => itens.find((item) => item.chave === chave);

export const listaCarregada = () => carregada;

function desenharOrientacao() {
  const pendentes = enviosPendentes().length;
  const livre = pendentes === 0 && temVideoEmAndamento();
  orientacao.hidden = !pendentes && !livre;
  orientacao.classList.toggle('orientacao-livre', livre);
  const texto = pendentes ? textoManterAberta(pendentes) : textosPagina.podeFechar;
  if (!orientacao.hidden && orientacao.textContent !== texto) orientacao.textContent = texto;
}

export function desenharItem(item) {
  const linha = linhas.get(item.chave);
  if (!linha) return;
  const mudanca = atualizarLinha(linha, item);
  if (mudanca && ESTADOS_ANUNCIADOS.includes(mudanca.estado)) {
    anunciar(`${mudanca.nome}: ${mudanca.titulo}. ${mudanca.detalhe}`);
  }
  desenharOrientacao();
}

function desenharMoldura() {
  carregando.hidden = carregada;
  vazia.hidden = !carregada || itens.length > 0;
  areaEnvio.classList.toggle('area-envio-grande', carregada && itens.length === 0);
  desenharOrientacao();
}

function acrescentarLinha(item, posicao) {
  const linha = criarLinha(item.chave);
  linhas.set(item.chave, linha);
  atualizarLinha(linha, item);
  lista.insertBefore(linha, lista.children[posicao] ?? null);
}

export function acrescentarNoTopo(novos) {
  itens = [...novos, ...itens];
  novos.forEach((item, posicao) => acrescentarLinha(item, posicao));
  desenharMoldura();
}

export function removerItem(chave) {
  const linha = linhas.get(chave);
  const vizinha = linha.nextElementSibling ?? linha.previousElementSibling;
  itens = itens.filter((item) => item.chave !== chave);
  linhas.delete(chave);
  linha.remove();
  desenharMoldura();
  const destino = vizinha?.querySelector('button') ?? document.querySelector('[data-acao="escolher-videos"]');
  destino.focus({ preventScroll: true });
}

/* O servidor pode listar o video antes de responder ao envio. A linha dele ja existe. */
function estaTerminandoEnvio({ nomeArquivo, tamanhoBytes }) {
  return itens.some(
    ({ envio }) =>
      envio?.estado === 'enviando' && envio.nomeArquivo === nomeArquivo && envio.tamanhoBytes === tamanhoBytes,
  );
}

/* Junta a resposta do servidor com o que ja esta na tela, sem trocar nada de lugar. */
export function receberVideos(videos) {
  const conhecidos = new Map(itens.filter(({ video }) => video).map((item) => [item.video.id, item]));
  const novos = [];
  for (const video of videos) {
    const item = conhecidos.get(video.id);
    if (item) {
      if (!item.video.textoPrazo) item.video = video;
      desenharItem(item);
    } else if (!estaTerminandoEnvio(video)) {
      novos.push({ chave: video.id, video });
    }
  }
  novos.sort((a, b) => b.video.recebidoEm.localeCompare(a.video.recebidoEm));
  for (const novo of novos) {
    let posicao = itens.findIndex(({ video }) => video && video.recebidoEm < novo.video.recebidoEm);
    if (posicao < 0) posicao = itens.length;
    itens.splice(posicao, 0, novo);
    acrescentarLinha(novo, posicao);
  }
  carregada = true;
  limparAviso(regiaoAviso);
  desenharMoldura();
}

export function avisarFalha(texto) {
  const textoAviso = texto || textosPagina.semConexao;
  if (regiaoAviso.textContent !== textoAviso) mostrarAviso(regiaoAviso, 'erro', textoAviso);
}

export function esvaziarLista() {
  itens = [];
  carregada = false;
  linhas.clear();
  lista.replaceChildren();
  limparAviso(regiaoAviso);
  desenharMoldura();
}

export function aoAgirNaLista(funcao) {
  lista.addEventListener('click', (evento) => {
    const botao = evento.target.closest('button[data-acao]');
    if (!botao) return;
    funcao(botao.dataset.acao, buscarItem(botao.closest('.linha-video').dataset.chave), botao);
  });
}
