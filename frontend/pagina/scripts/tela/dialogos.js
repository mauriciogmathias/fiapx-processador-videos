import { conferirPreenchido } from '../regras/conferencias.js';
import { textoContinuarEnvios, textoSairComEnvios, textosConferencia, textosPagina } from '../regras/textos.js';
import { liberar, ocupar, estaOcupado } from './botoes.js';
import { esconderSenha, limparErro, mostrarErros } from './campos.js';

const dialogoSair = document.getElementById('dialogo-sair');
const dialogoSessao = document.getElementById('dialogo-sessao');
const campoSenha = document.getElementById('sessao-senha');

export function confirmarSaida(quantidade) {
  document.getElementById('dialogo-sair-titulo').textContent = textoSairComEnvios(quantidade);
  dialogoSair.returnValue = '';
  dialogoSair.showModal();
  return new Promise((resolver) => {
    dialogoSair.addEventListener('close', () => resolver(dialogoSair.returnValue === 'sair'), { once: true });
  });
}

/* Termina com true quando a pessoa entra e com false quando ela desiste. */
export function pedirSenhaDeNovo({ nomeUsuario, quantidade, entrar }) {
  document.getElementById('dialogo-sessao-texto').textContent = textoContinuarEnvios(quantidade);
  document.querySelector('[data-nome-sessao]').textContent = nomeUsuario;
  dialogoSessao.returnValue = '';
  campoSenha.value = '';
  esconderSenha(campoSenha);
  limparErro(campoSenha);
  dialogoSessao.showModal();
  campoSenha.focus();

  const formulario = dialogoSessao.querySelector('form');
  const botao = formulario.querySelector('[type="submit"]');
  formulario.onsubmit = async (evento) => {
    evento.preventDefault();
    if (estaOcupado(botao)) return;
    if (mostrarErros([[campoSenha, conferirPreenchido(campoSenha.value, textosConferencia.senhaVazia)]])) return;
    ocupar(botao, 'Entrando…');
    try {
      await entrar({ nomeUsuario, senha: campoSenha.value });
      dialogoSessao.close('entrou');
    } catch (erro) {
      mostrarErros([[campoSenha, (erro.codigo && erro.message) || textosPagina.semResposta]]);
    } finally {
      liberar(botao);
    }
  };
  return new Promise((resolver) => {
    dialogoSessao.addEventListener('close', () => resolver(dialogoSessao.returnValue === 'entrou'), { once: true });
  });
}

export function iniciarDialogos() {
  dialogoSair.querySelector('[data-acao="continuar"]').addEventListener('click', () => dialogoSair.close(''));
  dialogoSair.querySelector('[data-acao="confirmar-saida"]').addEventListener('click', () => dialogoSair.close('sair'));
  /* Com o login a caminho, fechar deixaria guardada a sessao de quem desistiu. */
  dialogoSessao.querySelector('[data-acao="desistir"]').addEventListener('click', () => {
    if (!estaOcupado(dialogoSessao.querySelector('[type="submit"]'))) dialogoSessao.close('');
  });
  /* Esc nao fecha: fechar por engano perderia os envios. */
  dialogoSessao.addEventListener('cancel', (evento) => evento.preventDefault());
  dialogoSessao.addEventListener('keydown', (evento) => {
    if (evento.key === 'Escape') evento.preventDefault();
  });
}
