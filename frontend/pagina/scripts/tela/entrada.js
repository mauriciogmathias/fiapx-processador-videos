import { conferirEmail, conferirNomeUsuario, conferirPreenchido, conferirSenha } from '../regras/conferencias.js';
import { textosConferencia, textosPagina } from '../regras/textos.js';
import { limparAviso, mostrarAviso } from './avisos.js';
import { estaOcupado, liberar, ocupar } from './botoes.js';
import { esconderSenha, limparErro, mostrarErros } from './campos.js';
import { mostrarTela } from './telas.js';

const formularioDe = (tela) => document.querySelector(`form[data-tela="${tela}"]`);
const campo = (id) => document.getElementById(id);
const regiaoDe = (formulario) => formulario.querySelector('[data-regiao-aviso]');

export function avisarEmEntrar(tipo, texto) {
  mostrarAviso(regiaoDe(formularioDe('entrar')), tipo, texto);
}

export function limparEntradas() {
  document.querySelectorAll('form[data-tela] .campo-entrada').forEach((entrada) => {
    if (entrada.id.includes('senha')) {
      entrada.value = '';
      esconderSenha(entrada);
    }
    limparErro(entrada);
  });
  document.querySelectorAll('[data-regiao-aviso]').forEach(limparAviso);
}

/* Ao sair, nada do que foi digitado fica para a proxima pessoa. */
export function esvaziarEntradas() {
  document.querySelectorAll('form[data-tela]').forEach((formulario) => formulario.reset());
  limparEntradas();
}

function aoEnviar(tela, textoOcupado, funcao) {
  const formulario = formularioDe(tela);
  const botao = formulario.querySelector('[type="submit"]');
  formulario.addEventListener('submit', async (evento) => {
    evento.preventDefault();
    if (estaOcupado(botao)) return;
    limparAviso(regiaoDe(formulario));
    try {
      await funcao(() => ocupar(botao, textoOcupado));
    } catch (erro) {
      mostrarAviso(regiaoDe(formulario), 'erro', (erro.codigo && erro.message) || textosPagina.semResposta);
    } finally {
      liberar(botao);
    }
  });
}

export function iniciarEntrada({ servico, aoEntrar, aoTrocarSenha, codigoDoLink }) {
  const nome = campo('entrar-nome');
  const senha = campo('entrar-senha');
  aoEnviar('entrar', 'Entrando…', async (ocuparBotao) => {
    /* Todo nome de usuario e minusculo, e o teclado do celular comeca com maiuscula. */
    const nomeUsuario = nome.value.trim().toLowerCase();
    const temErro = mostrarErros([
      [nome, conferirPreenchido(nomeUsuario, textosConferencia.nomeVazio)],
      [senha, conferirPreenchido(senha.value, textosConferencia.senhaVazia)],
    ]);
    if (temErro) return;
    /* Nenhuma conta tem nome ou senha fora das regras do cadastro. */
    if (conferirNomeUsuario(nomeUsuario) || conferirSenha(senha.value)) {
      avisarEmEntrar('erro', textosPagina.credenciaisErradas);
      return;
    }
    ocuparBotao();
    aoEntrar(await servico.entrar({ nomeUsuario, senha: senha.value }));
  });

  const nomeNovo = campo('criar-nome');
  const emailNovo = campo('criar-email');
  const senhaDaConta = campo('criar-senha');
  aoEnviar('criar-conta', 'Criando conta…', async (ocuparBotao) => {
    const pedidoCadastro = { nomeUsuario: nomeNovo.value.trim(), email: emailNovo.value.trim(), senha: senhaDaConta.value };
    const temErro = mostrarErros([
      [nomeNovo, conferirNomeUsuario(pedidoCadastro.nomeUsuario)],
      [emailNovo, conferirEmail(pedidoCadastro.email)],
      [senhaDaConta, conferirSenha(pedidoCadastro.senha)],
    ]);
    if (temErro) return;
    ocuparBotao();
    try {
      aoEntrar(await servico.criarConta(pedidoCadastro));
    } catch (erro) {
      if (erro.codigo !== 'campo') throw erro;
      mostrarErros([
        [nomeNovo, erro.campos.nomeUsuario],
        [emailNovo, erro.campos.email],
        [senhaDaConta, erro.campos.senha],
      ]);
    }
  });

  const email = campo('esqueci-email');
  aoEnviar('esqueci-senha', 'Enviando link…', async (ocuparBotao) => {
    const endereco = email.value.trim();
    if (mostrarErros([[email, conferirEmail(endereco)]])) return;
    ocuparBotao();
    try {
      await servico.pedirLinkSenha({ email: endereco });
    } catch (erro) {
      if (erro.codigo !== 'campo') throw erro;
      mostrarErros([[email, erro.campos.email]]);
      return;
    }
    document.querySelector('[data-endereco]').textContent = endereco;
    mostrarTela('link-enviado');
  });
  document.querySelector('[data-acao="enviar-outro-link"]').addEventListener('click', () => {
    mostrarTela('esqueci-senha');
  });

  const senhaNova = campo('nova-senha');
  aoEnviar('senha-nova', 'Salvando…', async (ocuparBotao) => {
    if (mostrarErros([[senhaNova, conferirSenha(senhaNova.value)]])) return;
    ocuparBotao();
    try {
      await servico.trocarSenha({ codigo: codigoDoLink(), senha: senhaNova.value });
      aoTrocarSenha();
      avisarEmEntrar('sucesso', textosPagina.senhaTrocada);
    } catch (erro) {
      if (erro.codigo === 'campo') mostrarErros([[senhaNova, erro.campos.senha]]);
      else if (erro.codigo === 'link') mostrarTela('link-recusado');
      else throw erro;
    }
  });
}
