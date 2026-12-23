import { dia, diaEHora, megabytes, quantidadeImagens, tamanho } from './formatos.js';

const modelo = document.getElementById('modelo-linha-video');
const FIM_VISIVEL_DO_NOME = 12;

const acoesPorEstado = {
  'aguardando-envio': [['cancelar', 'Cancelar']],
  enviando: [['cancelar', 'Cancelar']],
  recusado: [['remover', 'Remover']],
  'conexao-caiu': [['tentar-de-novo', 'Tentar de novo'], ['remover', 'Remover']],
  concluido: [['baixar', 'Baixar zip']],
  erro: [['enviar-outro-video', 'Enviar outro vídeo']],
};

function estadoDoServidor(video) {
  if (video.status === 'CONCLUIDO') return video.arquivoExpirado ? 'prazo-encerrado' : 'concluido';
  if (video.status === 'ERRO') return video.arquivoExpirado ? 'erro-antigo' : 'erro';
  return { RECEBIDO: 'recebido', PROCESSANDO: 'processando' }[video.status];
}

/* Um item da lista tem "envio" (ainda na pagina) ou "video" (ja no servidor). */
export function descreverItem({ envio, video }) {
  if (envio) {
    const porcentagem = envio.tamanhoBytes ? Math.floor((envio.enviadoBytes * 100) / envio.tamanhoBytes) : 0;
    const base = { estado: envio.estado, nome: envio.nomeArquivo };
    if (envio.estado === 'enviando') {
      const detalhe = `${megabytes(envio.enviadoBytes)} de ${tamanho(envio.tamanhoBytes)}`;
      return { ...base, titulo: `Enviando, ${porcentagem}%`, detalhe, porcentagem };
    }
    if (envio.estado === 'aguardando-envio') {
      return { ...base, titulo: 'Aguardando envio', detalhe: envio.motivo || tamanho(envio.tamanhoBytes) };
    }
    return { ...base, titulo: 'Não enviado', detalhe: envio.motivo };
  }
  const estado = estadoDoServidor(video);
  const base = { estado, nome: video.nomeArquivo };
  const recebido = `${tamanho(video.tamanhoBytes)}, enviado ${diaEHora(new Date(video.recebidoEm))}`;
  const imagens = () => quantidadeImagens(video.quantidadeFrames);
  const prazo = () => new Date(video.disponivelAte);
  switch (estado) {
    case 'recebido':
      return { ...base, titulo: 'Recebido', detalhe: recebido };
    case 'processando':
      return { ...base, titulo: 'Processando', detalhe: recebido };
    case 'concluido':
      return { ...base, titulo: `Concluído, ${imagens()}`, detalhe: `Baixe até ${diaEHora(prazo())}` };
    case 'prazo-encerrado':
      return {
        ...base,
        titulo: 'Prazo encerrado',
        detalhe: video.textoPrazo
          ? `${imagens()}. ${video.textoPrazo}`
          : `${imagens()}, zip apagado em ${dia(prazo())}`,
      };
    default:
      return { ...base, titulo: 'Erro', detalhe: video.mensagemErro };
  }
}

function trocarTexto(elemento, texto) {
  if (elemento.textContent !== texto) elemento.textContent = texto;
}

function atualizarProgresso(linha, descricao) {
  let barra = linha.querySelector('.barra-progresso');
  if (descricao.porcentagem === undefined) {
    barra?.remove();
    return;
  }
  if (!barra) {
    barra = document.createElement('progress');
    barra.className = 'barra-progresso';
    barra.max = 100;
    barra.setAttribute('role', 'progressbar');
    barra.setAttribute('aria-label', `Envio de ${descricao.nome}`);
    linha.prepend(barra);
  }
  barra.value = descricao.porcentagem;
}

function criarBotao(acao, texto, nome) {
  const botao = document.createElement('button');
  botao.type = 'button';
  botao.className = `botao ${acao === 'baixar' ? 'botao-escuro' : 'botao-contorno'}`;
  botao.dataset.acao = acao;
  botao.textContent = texto;
  botao.setAttribute('aria-label', `${texto}: ${nome}`);
  return botao;
}

export function criarLinha(chave) {
  const linha = modelo.content.firstElementChild.cloneNode(true);
  linha.dataset.chave = chave;
  return linha;
}

/* So toca no que mudou: os botoes continuam os mesmos enquanto o estado for o mesmo. */
export function atualizarLinha(linha, item) {
  const descricao = descreverItem(item);
  const mudouEstado = linha.dataset.estado !== descricao.estado;
  const nome = linha.querySelector('.nome-arquivo');
  if (nome.title !== descricao.nome) {
    const letras = [...descricao.nome];
    const corte = Math.max(1, letras.length - FIM_VISIVEL_DO_NOME);
    nome.title = descricao.nome;
    nome.querySelector('.nome-arquivo-inicio').textContent = letras.slice(0, corte).join('');
    nome.querySelector('.nome-arquivo-fim').textContent = letras.slice(corte).join('');
  }
  trocarTexto(linha.querySelector('.linha-video-estado'), descricao.titulo);
  trocarTexto(linha.querySelector('.linha-video-detalhe'), descricao.detalhe);
  atualizarProgresso(linha, descricao);
  if (!mudouEstado) return null;

  const anterior = linha.dataset.estado;
  const acoes = linha.querySelector('.linha-video-acoes');
  const novas = acoesPorEstado[descricao.estado] ?? [];
  const atuais = [...acoes.children].map((botao) => botao.dataset.acao).join();
  if (atuais !== novas.map(([acao]) => acao).join()) {
    const tinhaFoco = acoes.contains(document.activeElement);
    acoes.replaceChildren(...novas.map(([acao, texto]) => criarBotao(acao, texto, descricao.nome)));
    if (tinhaFoco) {
      linha.tabIndex = -1;
      (acoes.firstElementChild ?? linha).focus({ preventScroll: true });
    }
  }
  linha.dataset.estado = descricao.estado;
  return anterior ? descricao : null;
}
