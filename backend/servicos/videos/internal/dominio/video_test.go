package dominio

import (
	"errors"
	"testing"
	"time"
	"uuid"
)

var (
	momentoRecebimento = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	momentoEvento      = momentoRecebimento.Add(time.Minute)
	donoTeste          = Dono{IdentificadorUsuario: uuid.MustParse("0193f0d2-0000-7000-8000-000000000001"), NomeUsuario: "maria.silva", Email: "maria@exemplo.com"}
)

func novoVideoNoStatus(t *testing.T, status Status) Video {
	t.Helper()
	video := NovoVideoRecebido(uuid.NewV7(), donoTeste, "aula-01.mp4", 1024, "videos/x.mp4", momentoRecebimento)
	switch status {
	case StatusRecebido:
	case StatusProcessando:
		video.MarcarProcessando(momentoRecebimento)
	case StatusConcluido:
		if _, erro := video.MarcarConcluido("zips/x.zip", 10, momentoRecebimento); erro != nil {
			t.Fatalf("preparar video concluido: %v", erro)
		}
	case StatusErro:
		if _, erro := video.MarcarErro(MotivoVideoIlegivel, momentoRecebimento); erro != nil {
			t.Fatalf("preparar video com erro: %v", erro)
		}
	}
	return video
}

func TestNovoVideoRecebido(t *testing.T) {
	t.Run("deve nascer RECEBIDO, sem data de finalizacao nem arquivos expirados", func(t *testing.T) {
		video := novoVideoNoStatus(t, StatusRecebido)
		if video.Status != StatusRecebido || !video.FinalizadoEm.IsZero() || video.ArquivosExpirados() {
			t.Fatalf("video inesperado: %+v", video)
		}
		if video.AtualizadoEm != momentoRecebimento || video.RecebidoEm != momentoRecebimento {
			t.Fatalf("datas inesperadas: %+v", video)
		}
	})
}

func TestMarcarProcessando(t *testing.T) {
	casos := []struct {
		nome           string
		statusInicial  Status
		deveMudar      bool
		statusEsperado Status
	}{
		{"deve passar de RECEBIDO para PROCESSANDO", StatusRecebido, true, StatusProcessando},
		{"deve ignorar o evento repetido quando ja esta PROCESSANDO", StatusProcessando, false, StatusProcessando},
		{"deve descartar o evento atrasado quando ja esta CONCLUIDO", StatusConcluido, false, StatusConcluido},
		{"deve descartar o evento atrasado quando ja esta em ERRO", StatusErro, false, StatusErro},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			video := novoVideoNoStatus(t, caso.statusInicial)
			atualizadoAntes := video.AtualizadoEm
			mudou := video.MarcarProcessando(momentoEvento)
			if mudou != caso.deveMudar || video.Status != caso.statusEsperado {
				t.Fatalf("mudou=%v status=%s", mudou, video.Status)
			}
			if !mudou && video.AtualizadoEm != atualizadoAntes {
				t.Fatal("um evento ignorado nao pode mudar a data de atualizacao")
			}
		})
	}
}

func TestMarcarConcluido(t *testing.T) {
	casos := []struct {
		nome          string
		statusInicial Status
		deveMudar     bool
	}{
		{"deve concluir um video PROCESSANDO", StatusProcessando, true},
		{"deve aceitar pular o PROCESSANDO quando o resultado chega antes", StatusRecebido, true},
		{"deve ignorar a conclusao repetida", StatusConcluido, false},
		{"nao deve sair do ERRO, que e final", StatusErro, false},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			video := novoVideoNoStatus(t, caso.statusInicial)
			statusAntes := video.Status
			mudou, erro := video.MarcarConcluido("zips/novo.zip", 245, momentoEvento)
			if erro != nil || mudou != caso.deveMudar {
				t.Fatalf("mudou=%v erro=%v", mudou, erro)
			}
			if !mudou {
				if video.Status != statusAntes || video.ChaveObjetoZip == "zips/novo.zip" {
					t.Fatalf("o video nao podia mudar: %+v", video)
				}
				return
			}
			if video.Status != StatusConcluido || video.ChaveObjetoZip != "zips/novo.zip" || video.QuantidadeFrames != 245 ||
				video.FinalizadoEm != momentoEvento || video.AtualizadoEm != momentoEvento {
				t.Fatalf("video concluido inesperado: %+v", video)
			}
		})
	}

	t.Run("deve recusar o resultado sem zip ou sem frames", func(t *testing.T) {
		for _, resultado := range []struct {
			chaveZip string
			frames   int
		}{{"", 10}, {"zips/x.zip", 0}, {"zips/x.zip", -1}} {
			video := novoVideoNoStatus(t, StatusProcessando)
			if mudou, erro := video.MarcarConcluido(resultado.chaveZip, resultado.frames, momentoEvento); mudou || !errors.Is(erro, ErroResultadoInvalido) {
				t.Fatalf("esperava ErroResultadoInvalido para %+v, recebeu mudou=%v erro=%v", resultado, mudou, erro)
			}
			if video.Status != StatusProcessando {
				t.Fatal("um resultado invalido nao pode mudar o status")
			}
		}
	})
}

func TestMarcarErro(t *testing.T) {
	casos := []struct {
		nome          string
		statusInicial Status
		deveMudar     bool
	}{
		{"deve marcar ERRO num video PROCESSANDO", StatusProcessando, true},
		{"deve aceitar pular o PROCESSANDO quando a falha chega antes", StatusRecebido, true},
		{"deve ignorar a falha repetida, sem pedir outra notificacao", StatusErro, false},
		{"nao deve sair do CONCLUIDO, que e final", StatusConcluido, false},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			video := novoVideoNoStatus(t, caso.statusInicial)
			mudou, erro := video.MarcarErro(MotivoFalhaProcessamento, momentoEvento)
			if erro != nil || mudou != caso.deveMudar {
				t.Fatalf("mudou=%v erro=%v", mudou, erro)
			}
			if mudou && (video.Status != StatusErro || video.MotivoErro != MotivoFalhaProcessamento || video.FinalizadoEm != momentoEvento) {
				t.Fatalf("video com erro inesperado: %+v", video)
			}
		})
	}

	t.Run("deve recusar motivo desconhecido", func(t *testing.T) {
		video := novoVideoNoStatus(t, StatusProcessando)
		if mudou, erro := video.MarcarErro("SAIDA_DO_FFMPEG", momentoEvento); mudou || !errors.Is(erro, ErroMotivoDesconhecido) {
			t.Fatalf("esperava ErroMotivoDesconhecido, recebeu mudou=%v erro=%v", mudou, erro)
		}
	})
}

func TestDisponivelAte(t *testing.T) {
	const prazoRetencao = 7 * 24 * time.Hour

	t.Run("nao deve ter prazo antes do status final", func(t *testing.T) {
		if _, existe := novoVideoNoStatus(t, StatusProcessando).DisponivelAte(prazoRetencao); existe {
			t.Fatal("nao esperava prazo")
		}
	})

	t.Run("deve somar o prazo de retencao a data de finalizacao", func(t *testing.T) {
		video := novoVideoNoStatus(t, StatusProcessando)
		if _, erro := video.MarcarConcluido("zips/x.zip", 1, momentoEvento); erro != nil {
			t.Fatalf("concluir: %v", erro)
		}
		disponivelAte, existe := video.DisponivelAte(prazoRetencao)
		if !existe || disponivelAte != momentoEvento.Add(prazoRetencao) {
			t.Fatalf("prazo inesperado: %v %v", disponivelAte, existe)
		}
	})

	t.Run("deve informar quando a retencao ja apagou os arquivos", func(t *testing.T) {
		video := novoVideoNoStatus(t, StatusConcluido)
		video.ArquivosExpiradosEm = momentoEvento
		if !video.ArquivosExpirados() {
			t.Fatal("esperava arquivos expirados")
		}
	})
}

func TestMotivoErro(t *testing.T) {
	t.Run("deve ter uma mensagem amigavel para cada motivo do contrato", func(t *testing.T) {
		for _, motivo := range []MotivoErro{MotivoVideoIlegivel, MotivoFormatoNaoPermitido, MotivoDuracaoExcedida, MotivoFalhaProcessamento} {
			if !motivo.Conhecido() || motivo.Mensagem() == "" {
				t.Fatalf("motivo sem mensagem: %s", motivo)
			}
		}
	})

	t.Run("nao deve ter mensagem para motivo desconhecido", func(t *testing.T) {
		if MotivoErro("OUTRO").Conhecido() || MotivoErro("OUTRO").Mensagem() != "" {
			t.Fatal("motivo desconhecido nao pode ter mensagem")
		}
	})
}
