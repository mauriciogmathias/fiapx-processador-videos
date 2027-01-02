/*
 * O codigo identifica um envio, e o servidor o reconhece quando o envio se repete. Feito a mao porque
 * crypto.randomUUID so existe com HTTPS ou em localhost, e a pagina pode ser aberta por outro endereco.
 */
export function criarCodigoEnvio() {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  const hexadecimal = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
  return hexadecimal.replace(/^(.{8})(.{4})(.{4})(.{4})/, '$1-$2-$3-$4-');
}
