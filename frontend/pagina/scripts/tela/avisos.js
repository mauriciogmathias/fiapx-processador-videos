export function mostrarAviso(regiao, tipo, texto) {
  const paragrafo = document.createElement('p');
  paragrafo.className = 'aviso-texto';
  paragrafo.textContent = texto;
  const aviso = document.createElement('div');
  aviso.className = `aviso aviso-${tipo}`;
  aviso.setAttribute('role', tipo === 'erro' ? 'alert' : 'status');
  aviso.append(paragrafo);
  regiao.replaceChildren(aviso);
}

export function limparAviso(regiao) {
  regiao.replaceChildren();
}
