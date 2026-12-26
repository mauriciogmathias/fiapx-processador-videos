const BYTES_POR_MEGABYTE = 1024 * 1024;

const formatoHora = new Intl.DateTimeFormat('pt-BR', { hour: '2-digit', minute: '2-digit' });
const formatoDia = new Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit' });
const formatoDiaComAno = new Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric' });

export function megabytes(bytes) {
  const valor = bytes / BYTES_POR_MEGABYTE;
  if (valor >= 10 || bytes === 0) return String(Math.round(valor));
  return Math.max(0.1, valor).toLocaleString('pt-BR', { maximumFractionDigits: 1 });
}

export function tamanho(bytes) {
  return `${megabytes(bytes)} MB`;
}

export function dia(data, agora = new Date()) {
  return (data.getFullYear() === agora.getFullYear() ? formatoDia : formatoDiaComAno).format(data);
}

export function diaEHora(data, agora = new Date()) {
  const ontem = new Date(agora);
  ontem.setDate(agora.getDate() - 1);
  let quando = dia(data, agora);
  if (data.toDateString() === agora.toDateString()) quando = 'hoje';
  if (data.toDateString() === ontem.toDateString()) quando = 'ontem';
  return `${quando} às ${formatoHora.format(data)}`;
}

export function quantidadeImagens(quantidade) {
  return quantidade === 1 ? '1 imagem' : `${quantidade.toLocaleString('pt-BR')} imagens`;
}
