const regiao = document.querySelector('[data-anuncios]');
let pendentes = [];
let espera = 0;

/* Junta as mudancas proximas numa frase so, para o leitor de tela nao repetir. */
export function anunciar(texto) {
  pendentes.push(texto);
  clearTimeout(espera);
  espera = setTimeout(() => {
    regiao.textContent = pendentes.join(' ');
    pendentes = [];
  }, 400);
}
