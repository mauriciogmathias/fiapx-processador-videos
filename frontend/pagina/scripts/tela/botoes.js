const textosOriginais = new WeakMap();

export function estaOcupado(botao) {
  return botao.getAttribute('aria-busy') === 'true';
}

export function ocupar(botao, texto) {
  textosOriginais.set(botao, botao.textContent);
  botao.textContent = texto;
  botao.setAttribute('aria-busy', 'true');
  botao.setAttribute('aria-disabled', 'true');
}

export function liberar(botao) {
  if (!estaOcupado(botao)) return;
  botao.textContent = textosOriginais.get(botao);
  botao.removeAttribute('aria-busy');
  botao.removeAttribute('aria-disabled');
}
