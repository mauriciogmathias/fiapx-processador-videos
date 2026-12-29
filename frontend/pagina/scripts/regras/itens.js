/*
 * Os videos da pagina, do mais recente para o mais antigo. Um item tem "envio" (ainda na pagina)
 * ou "video" (ja no servidor), e guarda a mesma "chave" do inicio ao fim. No envio, ela e o codigo que
 * o servidor devolve no video.
 */
export function criarItens() {
  let itens = [];
  let carregados = false;

  function acrescentarPorData(item) {
    let posicao = itens.findIndex(({ video }) => video && video.recebidoEm < item.video.recebidoEm);
    if (posicao < 0) posicao = itens.length;
    itens.splice(posicao, 0, item);
    return { item, posicao };
  }

  return {
    estaoCarregados: () => carregados,
    estaoVazios: () => itens.length === 0,
    buscar: (chave) => itens.find((item) => item.chave === chave),
    enviosPendentes: () =>
      itens.filter(({ envio }) => envio && ['aguardando-envio', 'enviando'].includes(envio.estado)),
    enviosQueFalharam: () => itens.filter(({ envio }) => envio?.estado === 'conexao-caiu'),
    /* Sair da pagina perderia tanto os que esperam quanto os que falharam. */
    quantidadeNaoEnviados: () =>
      itens.filter(({ envio }) => envio && ['aguardando-envio', 'enviando', 'conexao-caiu'].includes(envio.estado)).length,
    temVideoEmAndamento: () =>
      itens.some(({ video }) => video && ['RECEBIDO', 'PROCESSANDO'].includes(video.status)),

    /* Com a aba escondida, so um envio justifica consultar: e a lista que percebe a volta da conexao (ADR 0011). */
    precisamDeConsulta({ falhou, abaEscondida }) {
      if (this.enviosPendentes().length) return true;
      return !abaEscondida && (falhou || !carregados || this.temVideoEmAndamento());
    },

    acrescentarNoTopo(novos) {
      itens = [...novos, ...itens];
    },

    remover(chave) {
      itens = itens.filter((item) => item.chave !== chave);
    },

    /* Junta a resposta do servidor com o que ja existe, sem trocar nada de lugar. */
    juntarVideos(videos) {
      const conhecidos = new Map(itens.filter(({ video }) => video).map((item) => [item.video.id, item]));
      const envios = new Map(itens.filter(({ envio }) => envio).map((item) => [item.chave, item]));
      const atualizados = [];
      const novos = [];
      for (const video of videos) {
        const item = conhecidos.get(video.id);
        const itemDoEnvio = envios.get(video.codigoEnvio);
        if (item) {
          /* Com "textoPrazo", o servidor ja recusou o download, e a lista pode estar atrasada. */
          if (!item.video.textoPrazo) item.video = video;
          atualizados.push(item);
        } else if (!itemDoEnvio) {
          novos.push({ chave: video.id, video });
        } else if (itemDoEnvio.envio.estado !== 'enviando') {
          /* O video chegou, mas a conexao caiu antes da resposta. Com o envio em curso, ela ainda vem. */
          delete itemDoEnvio.envio;
          itemDoEnvio.video = video;
          atualizados.push(itemDoEnvio);
        }
      }
      novos.sort((primeiro, segundo) => segundo.video.recebidoEm.localeCompare(primeiro.video.recebidoEm));
      carregados = true;
      return { atualizados, acrescentados: novos.map(acrescentarPorData) };
    },

    esvaziar() {
      itens = [];
      carregados = false;
    },
  };
}
