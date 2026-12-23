import { textosConferencia } from './textos.js';

export function mostrarErro(campo, texto) {
  const erro = document.getElementById(`${campo.id}-erro`);
  campo.setAttribute('aria-invalid', 'true');
  erro.textContent = texto;
  erro.hidden = false;
}

export function limparErro(campo) {
  const erro = document.getElementById(`${campo.id}-erro`);
  campo.removeAttribute('aria-invalid');
  if (!erro) return;
  erro.textContent = '';
  erro.hidden = true;
}

/* Recebe pares [campo, texto do erro] e leva o foco ao primeiro com erro. */
export function mostrarErros(erros) {
  const comErro = erros.filter(([, texto]) => texto);
  comErro.forEach(([campo, texto]) => mostrarErro(campo, texto));
  comErro[0]?.[0].focus();
  return comErro.length > 0;
}

export function conferirPreenchido(valor, textoVazio) {
  return valor ? '' : textoVazio;
}

export function conferirNomeUsuario(valor) {
  return /^[a-z0-9._-]{3,30}$/.test(valor) ? '' : textosConferencia.nomeInvalido;
}

export function conferirEmail(valor) {
  return /^[^\s@]+@[^\s@.]+(?:\.[^\s@.]+)+$/.test(valor) ? '' : textosConferencia.emailInvalido;
}

export function conferirSenha(valor) {
  const quantidade = [...valor].length;
  return quantidade >= 8 && quantidade <= 128 ? '' : textosConferencia.senhaInvalida;
}

export function esconderSenha(campo) {
  const botao = document.querySelector(`[aria-controls="${campo.id}"]`);
  campo.type = 'password';
  botao.textContent = 'Mostrar';
  botao.setAttribute('aria-label', 'Mostrar a senha');
}

export function iniciarCampos() {
  document.querySelectorAll('.campo-entrada').forEach((campo) => {
    campo.addEventListener('input', () => limparErro(campo));
  });
  document.querySelectorAll('.campo-mostrar-senha').forEach((botao) => {
    const campo = document.getElementById(botao.getAttribute('aria-controls'));
    botao.addEventListener('click', () => {
      if (campo.type === 'text') {
        esconderSenha(campo);
        return;
      }
      campo.type = 'text';
      botao.textContent = 'Esconder';
      botao.setAttribute('aria-label', 'Esconder a senha');
    });
  });
}
