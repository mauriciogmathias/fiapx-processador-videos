const titulos = {
  entrar: 'Entrar',
  'criar-conta': 'Criar conta',
  'esqueci-senha': 'Esqueci minha senha',
  'link-enviado': 'Confira seu e-mail',
  'senha-nova': 'Criar senha nova',
  'link-recusado': 'Criar senha nova',
  videos: 'Meus vídeos',
};

const areaEntrada = document.querySelector('[data-area-entrada]');

export function telaAtual() {
  return document.querySelector('[data-tela]:not([hidden])')?.dataset.tela;
}

export function mostrarTela(nome) {
  if (telaAtual() === nome) return;
  const primeira = telaAtual() === undefined;
  document.querySelectorAll('[data-tela]').forEach((tela) => {
    tela.hidden = tela.dataset.tela !== nome;
  });
  areaEntrada.hidden = nome === 'videos';
  document.title = `${titulos[nome]} | FIAP X`;
  if (primeira) return;
  window.scrollTo(0, 0);
  document.querySelector(`[data-tela="${nome}"] h1`).focus({ preventScroll: true });
}
