/*
 * Os videos da pagina, do mais recente para o mais antigo. Um item tem "envio" (ainda na pagina)
 * ou "video" (ja no servidor), e guarda a mesma "chave" do inicio ao fim.
 */
export function criarItens() {
  let itens = [];
  let carregados = false;

  /* O servidor pode listar o video antes de responder ao envio. O item dele ja existe. */
  function estaTerminandoEnvio({ nomeArquivo, tamanhoBytes }) {
    return itens.some(
      ({ envio }) =>
        envio?.estado === 'enviando' && envio.nomeArquivo === nomeArquivo && envio.tamanhoBytes === tamanhoBytes,
    );
  }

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
    temVideoEmAndamento: () =>
      itens.some(({ video }) => video && ['RECEBIDO', 'PROCESSANDO'].includes(video.status)),

    acrescentarNoTopo(novos) {
      itens = [...novos, ...itens];
    },

    remover(chave) {
      itens = itens.filter((item) => item.chave !== chave);
    },

    /* Junta a resposta do servidor com o que ja existe, sem trocar nada de lugar. */
    juntarVideos(videos) {
      const conhecidos = new Map(itens.filter(({ video }) => video).map((item) => [item.video.id, item]));
      const atualizados = [];
      const novos = [];
      for (const video of videos) {
        const item = conhecidos.get(video.id);
        if (item) {
          /* Com "textoPrazo", o servidor ja recusou o download, e a lista pode estar atrasada. */
          if (!item.video.textoPrazo) item.video = video;
          atualizados.push(item);
        } else if (!estaTerminandoEnvio(video)) {
          novos.push({ chave: video.id, video });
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
