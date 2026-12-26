import { dia, diaEHora, megabytes, quantidadeImagens, tamanho } from './formatos.js';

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
