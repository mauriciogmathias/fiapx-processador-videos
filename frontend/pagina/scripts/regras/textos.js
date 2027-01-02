/* Conferências feitas antes de chamar o servidor, com os mesmos textos dele. */
export const textosConferencia = {
  nomeVazio: 'Informe o nome de usuário.',
  senhaVazia: 'Informe a senha.',
  nomeInvalido:
    'O nome de usuário deve ter de 3 a 30 caracteres, só com letras minúsculas, números, ponto, hífen ou sublinhado.',
  emailInvalido: 'Informe um e-mail válido.',
  senhaInvalida: 'A senha deve ter de 8 a 128 caracteres.',
  formatoRecusado: 'Envie um vídeo .mp4, .avi, .mov, .mkv, .wmv, .flv ou .webm.',
  muitoGrande: 'O vídeo excede o limite de 500 MB.',
};

export const textosPagina = {
  credenciaisErradas: 'Nome de usuário ou senha incorretos.',
  sessaoTerminada: 'Sua sessão expirou. Entre novamente.',
  senhaTrocada: 'Senha trocada. Entre com a senha nova.',
  semConexao: 'Sem conexão com o FIAP X. A lista pode estar desatualizada. Vamos tentar de novo em instantes.',
  semResposta: 'Sem conexão com o FIAP X. Tente de novo em instantes.',
  conexaoCaiu: 'A conexão caiu durante o envio.',
  continuaAoEntrar: 'Continua quando você entrar.',
  continuaComConexao: 'Continua quando a conexão voltar.',
  servidorFalhou: 'Falha no servidor. Vamos tentar de novo em instantes.',
  podeFechar: 'Já pode fechar esta página. Avisamos por e-mail quando cada vídeo terminar.',
};

export function textoManterAberta(quantidade) {
  const restante = quantidade === 1 ? 'falta 1 envio' : `faltam ${quantidade} envios`;
  return `Mantenha esta página aberta: ${restante}.`;
}

export function textoSoltar(quantidade) {
  if (!quantidade) return 'Solte para enviar';
  return quantidade === 1 ? 'Solte para enviar 1 arquivo' : `Solte para enviar ${quantidade} arquivos`;
}

export function textoContinuarEnvios(quantidade) {
  const envios =
    quantidade === 1 ? 'O envio que faltava continua' : `Os ${quantidade} envios que faltavam continuam`;
  return `${envios} assim que você entrar. Nada se perde se você não sair desta página.`;
}

export function textoSairComEnvios(quantidade) {
  const envios = quantidade === 1 ? '1 envio' : `${quantidade} envios`;
  return `Sair e cancelar ${envios}?`;
}
