/*
 * Toda falha esperada é um ErroServico com um destes códigos:
 *   credenciais, tentativas, sessao, campo, link, email,
 *   recusado, cheio, zip-vencido, servidor, conexao
 * O texto é o que o servidor mandou; em "conexao" não há resposta, e o texto fica vazio.
 * No código "campo", a propriedade "campos" diz o texto de cada campo.
 */
const CHAVE_SESSAO = 'fiapx.sessao';
const TEMPO_MAXIMO_RESPOSTA = 30 * 1000;

const codigosDoServidor = {
  CREDENCIAIS_INVALIDAS: 'credenciais',
  MUITAS_TENTATIVAS: 'tentativas',
  TOKEN_INVALIDO: 'sessao',
  LINK_SENHA_INVALIDO: 'link',
  ENVIO_INDISPONIVEL: 'email',
  ARQUIVO_AUSENTE: 'recusado',
  ARQUIVO_MUITO_GRANDE: 'recusado',
  FORMATO_NAO_ACEITO: 'recusado',
  SERVICO_SATURADO: 'cheio',
  ARQUIVO_EXPIRADO: 'zip-vencido',
};

const camposDoServidor = {
  NOME_USUARIO_INVALIDO: 'nomeUsuario',
  NOME_USUARIO_EM_USO: 'nomeUsuario',
  EMAIL_INVALIDO: 'email',
  EMAIL_EM_USO: 'email',
  SENHA_INVALIDA: 'senha',
};

export class ErroServico extends Error {
  constructor(codigo, texto = '', campos = {}) {
    super(texto);
    this.codigo = codigo;
    this.campos = campos;
  }
}

/* Uma sessao que nao da para ler vale como nenhuma, e a pagina abre em Entrar. */
const lerSessao = () => lerJson(sessionStorage.getItem(CHAVE_SESSAO));

function guardarSessao(nomeUsuario, token) {
  sessionStorage.setItem(CHAVE_SESSAO, JSON.stringify({ nomeUsuario, token }));
  return { nomeUsuario };
}

const lerToken = () => lerSessao()?.token ?? '';

/* A pessoa entrou de novo enquanto um pedido com o token anterior ainda estava a caminho. */
function sessaoFoiTrocada(corpo, tokenUsado) {
  const tokenAtual = lerToken();
  return corpo?.codigo === 'TOKEN_INVALIDO' && tokenAtual !== '' && tokenAtual !== tokenUsado;
}

/* Sem o corpo de erro dos serviços, quem respondeu foi o proxy, com o serviço fora do ar. */
function traduzirErro(corpo) {
  if (!corpo?.codigo) return new ErroServico('conexao');
  const { codigo, mensagem } = corpo;
  if (codigo === 'TOKEN_INVALIDO') sessionStorage.removeItem(CHAVE_SESSAO);
  const campo = camposDoServidor[codigo];
  if (campo) return new ErroServico('campo', mensagem, { [campo]: mensagem });
  return new ErroServico(codigosDoServidor[codigo] ?? 'servidor', mensagem);
}

function lerJson(texto) {
  try {
    return JSON.parse(texto);
  } catch {
    return null;
  }
}

async function chamar(metodo, caminho, { corpo, comSessao = false } = {}) {
  const cabecalhos = {};
  if (corpo) cabecalhos['Content-Type'] = 'application/json';
  const token = lerToken();
  if (comSessao) cabecalhos.Authorization = `Bearer ${token}`;
  let resposta;
  let conteudo;
  try {
    resposta = await fetch(caminho, {
      method: metodo,
      headers: cabecalhos,
      body: corpo && JSON.stringify(corpo),
      signal: AbortSignal.timeout(TEMPO_MAXIMO_RESPOSTA),
    });
    conteudo = lerJson(await resposta.text());
  } catch {
    throw new ErroServico('conexao');
  }
  if (comSessao && sessaoFoiTrocada(conteudo, token)) return chamar(metodo, caminho, { corpo, comSessao });
  if (!resposta.ok) throw traduzirErro(conteudo);
  return conteudo;
}

export function retomarSessao() {
  const sessao = lerSessao();
  return sessao && { nomeUsuario: sessao.nomeUsuario };
}

export async function entrar({ nomeUsuario, senha }) {
  const { token } = await chamar('POST', '/api/autenticacao/login', { corpo: { nomeUsuario, senha } });
  return guardarSessao(nomeUsuario, token);
}

export async function criarConta({ nomeUsuario, email, senha }) {
  const conta = await chamar('POST', '/api/autenticacao/cadastro', { corpo: { nomeUsuario, email, senha } });
  return guardarSessao(conta.nomeUsuario, conta.token);
}

export function sair() {
  sessionStorage.removeItem(CHAVE_SESSAO);
}

export async function pedirLinkSenha({ email }) {
  await chamar('POST', '/api/autenticacao/recuperacao-senha', { corpo: { email } });
}

export async function trocarSenha({ codigo, senha }) {
  await chamar('POST', '/api/autenticacao/nova-senha', { corpo: { codigo, senha } });
}

export async function listarVideos() {
  const { videos } = await chamar('GET', '/api/videos', { comSessao: true });
  return videos;
}

/* XMLHttpRequest, porque fetch não informa o progresso do envio. */
export function enviarVideo({ codigo, arquivo, aoAvancar, sinal }) {
  return new Promise((resolver, rejeitar) => {
    const formulario = new FormData();
    formulario.append('arquivo', arquivo);
    const token = lerToken();
    const envio = new XMLHttpRequest();
    envio.open('POST', '/api/videos');
    envio.setRequestHeader('Authorization', `Bearer ${token}`);
    envio.setRequestHeader('Codigo-Envio', codigo);
    /* O total enviado inclui o formulário em volta do arquivo. */
    envio.upload.addEventListener('progress', ({ loaded }) => aoAvancar(Math.min(loaded, arquivo.size)));
    envio.addEventListener('load', () => {
      const conteudo = lerJson(envio.responseText);
      if (envio.status === 202) resolver(conteudo);
      else if (sessaoFoiTrocada(conteudo, token)) resolver(enviarVideo({ codigo, arquivo, aoAvancar, sinal }));
      else rejeitar(traduzirErro(conteudo));
    });
    envio.addEventListener('error', () => rejeitar(new ErroServico('conexao')));
    envio.addEventListener('abort', () => rejeitar(sinal.reason));
    sinal.addEventListener('abort', () => envio.abort(), { once: true });
    envio.send(formulario);
  });
}

/* Com "download", um link que falhe não tira a pessoa da página nem interrompe os envios. */
export async function baixarZip({ id }) {
  const { url } = await chamar('POST', `/api/videos/${id}/link-download`, { comSessao: true });
  const caminho = document.createElement('a');
  caminho.href = url;
  caminho.download = '';
  caminho.click();
}
