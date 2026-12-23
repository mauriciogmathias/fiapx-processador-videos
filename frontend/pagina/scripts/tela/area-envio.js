import { textoSoltar } from '../regras/textos.js';

const seletor = document.querySelector('[data-seletor-arquivos]');
const areaSoltar = document.querySelector('[data-area-soltar]');
const tituloSoltar = document.querySelector('[data-area-soltar-titulo]');

export const abrirSeletor = () => seletor.click();

export function iniciarAreaEnvio({ podeReceber, aoEscolher }) {
  document.querySelector('[data-acao="escolher-videos"]').addEventListener('click', abrirSeletor);
  seletor.addEventListener('change', () => {
    if (seletor.files.length) aoEscolher(seletor.files);
    seletor.value = '';
  });

  const trazArquivos = (evento) => evento.dataTransfer?.types.includes('Files');
  let entradas = 0;
  const esconder = () => {
    entradas = 0;
    areaSoltar.hidden = true;
  };

  window.addEventListener('dragenter', (evento) => {
    if (!trazArquivos(evento) || !podeReceber()) return;
    evento.preventDefault();
    entradas += 1;
    tituloSoltar.textContent = textoSoltar(evento.dataTransfer.items?.length);
    areaSoltar.hidden = false;
  });
  /* Impede que o navegador abra o arquivo quando ele e solto fora de hora. */
  window.addEventListener('dragover', (evento) => {
    if (trazArquivos(evento)) evento.preventDefault();
  });
  window.addEventListener('dragleave', () => {
    if (areaSoltar.hidden) return;
    entradas -= 1;
    if (entradas <= 0) esconder();
  });
  window.addEventListener('drop', (evento) => {
    if (!trazArquivos(evento)) return;
    evento.preventDefault();
    esconder();
    if (podeReceber() && evento.dataTransfer.files.length) aoEscolher(evento.dataTransfer.files);
  });
}
