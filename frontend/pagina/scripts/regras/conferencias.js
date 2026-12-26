import { textosConferencia } from './textos.js';

const TAMANHO_MAXIMO = 500 * 1024 * 1024;
const FORMATOS = ['.mp4', '.avi', '.mov', '.mkv', '.wmv', '.flv', '.webm'];

/* Cada conferencia devolve o texto do erro, ou um texto vazio quando esta tudo certo. */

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

export function conferirArquivo({ name: nomeArquivo, size: tamanhoBytes }) {
  const nome = nomeArquivo.toLowerCase();
  if (!FORMATOS.some((formato) => nome.endsWith(formato))) return textosConferencia.formatoRecusado;
  if (tamanhoBytes > TAMANHO_MAXIMO) return textosConferencia.muitoGrande;
  return '';
}
