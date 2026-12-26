package eventos

import (
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"
)

var (
	identificadorEventoTeste = uuid.MustParse("0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f")
	identificadorVideoTeste  = uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30")
)

func TestCodificarEDecodificar(t *testing.T) {
	t.Run("deve montar o envelope do contrato com a data em UTC", func(t *testing.T) {
		ocorridoEm := time.Date(2026, 12, 14, 15, 30, 0, 0, time.FixedZone("BRT", -3*60*60))
		conteudo, erro := Codificar(identificadorEventoTeste, TipoVideoEnviado, ocorridoEm, VideoEnviado{IdentificadorVideo: identificadorVideoTeste, ChaveObjetoVideo: "videos/0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30.mp4"})
		if erro != nil {
			t.Fatalf("codificar: %v", erro)
		}
		esperado := `{"idEvento":"0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f","tipo":"video.enviado","versao":1,"ocorridoEm":"2026-12-14T18:30:00Z",` +
			`"dados":{"idVideo":"0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30","chaveObjetoVideo":"videos/0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30.mp4"}}`
		if string(conteudo) != esperado {
			t.Fatalf("envelope inesperado:\n%s", conteudo)
		}
	})

	t.Run("deve montar o pedido de notificacao so com os campos do status (RF08, RL19)", func(t *testing.T) {
		pedido := NotificacaoSolicitada{IdentificadorVideo: identificadorVideoTeste, Email: "maria@exemplo.com", NomeUsuario: "maria", NomeArquivo: "aula.mp4"}
		pedidoConcluido, pedidoErro := pedido, pedido
		pedidoConcluido.Status, pedidoConcluido.QuantidadeFrames, pedidoConcluido.DisponivelAte = "CONCLUIDO", 245, time.Date(2026, 12, 21, 18, 30, 0, 0, time.UTC)
		pedidoErro.Status, pedidoErro.Mensagem = "ERRO", "falhou"
		camposComuns := `"dados":{"idVideo":"0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30","email":"maria@exemplo.com","nomeUsuario":"maria","nomeArquivo":"aula.mp4",`
		casos := map[string]NotificacaoSolicitada{
			camposComuns + `"status":"CONCLUIDO","quantidadeFrames":245,"disponivelAte":"2026-12-21T18:30:00Z"}}`: pedidoConcluido,
			camposComuns + `"status":"ERRO","mensagem":"falhou"}}`:                                                pedidoErro,
		}
		for esperado, pedido := range casos {
			conteudo, erro := Codificar(identificadorEventoTeste, TipoNotificacaoSolicitada, time.Now(), pedido)
			if erro != nil || !strings.HasSuffix(string(conteudo), esperado) {
				t.Errorf("esperava terminar com:\n%s\nrecebeu (erro %v):\n%s", esperado, erro, conteudo)
			}
		}
	})

	t.Run("deve ler de volta os dados de cada tipo de mensagem", func(t *testing.T) {
		enviado := VideoProcessado{IdentificadorVideo: identificadorVideoTeste, ChaveObjetoZip: "zips/x.zip", QuantidadeFrames: 245, TamanhoZipBytes: 1024, Tentativa: 2}
		conteudo, erro := Codificar(identificadorEventoTeste, TipoVideoProcessado, time.Now(), enviado)
		if erro != nil {
			t.Fatalf("codificar: %v", erro)
		}
		envelope, erro := Decodificar(conteudo)
		if erro != nil {
			t.Fatalf("decodificar: %v", erro)
		}
		var recebido VideoProcessado
		if erro := envelope.LerDados(&recebido); erro != nil {
			t.Fatalf("ler dados: %v", erro)
		}
		if envelope.Tipo != TipoVideoProcessado || envelope.IdentificadorEvento != identificadorEventoTeste || recebido != enviado {
			t.Fatalf("mensagem inesperada: %+v %+v", envelope, recebido)
		}
	})

	t.Run("deve ignorar campos que nao conhece, no envelope e nos dados", func(t *testing.T) {
		conteudo := `{"idEvento":"0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f","tipo":"video.falhou","versao":1,"ocorridoEm":"2026-12-14T18:30:00Z",` +
			`"origem":"processador","dados":{"idVideo":"0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30","codigoMotivo":"VIDEO_ILEGIVEL","tentativa":1,"detalhe":"novo"}}`
		envelope, erro := Decodificar([]byte(conteudo))
		if erro != nil {
			t.Fatalf("decodificar: %v", erro)
		}
		var falha VideoFalhou
		if erro := envelope.LerDados(&falha); erro != nil || falha.CodigoMotivo != MotivoVideoIlegivel {
			t.Fatalf("dados inesperados: %+v %v", falha, erro)
		}
	})
}

func TestCodificarSenhaNovaSolicitada(t *testing.T) {
	t.Run("deve seguir o formato do contrato", func(t *testing.T) {
		corpo, erro := Codificar(identificadorEventoTeste, TipoSenhaNovaSolicitada, time.Date(2026, time.December, 22, 17, 0, 0, 0, time.UTC), SenhaNovaSolicitada{
			IdentificadorPedido: identificadorEventoTeste, Email: "maria@exemplo.com", NomeUsuario: "maria",
			Link: "http://localhost:8080/#/nova-senha/CODIGO", ExpiraEm: time.Date(2026, time.December, 22, 17, 30, 0, 0, time.UTC),
		})
		esperado := `{"idEvento":"` + identificadorEventoTeste.String() + `","tipo":"senha-nova.solicitada","versao":1,"ocorridoEm":"2026-12-22T17:00:00Z",` +
			`"dados":{"idPedido":"` + identificadorEventoTeste.String() + `","email":"maria@exemplo.com","nomeUsuario":"maria",` +
			`"link":"http://localhost:8080/#/nova-senha/CODIGO","expiraEm":"2026-12-22T17:30:00Z"}}`
		if erro != nil || string(corpo) != esperado {
			t.Fatalf("erro=%v corpo=%s", erro, corpo)
		}
	})
}

func TestRecusarEnvelopeInvalido(t *testing.T) {
	casos := []struct {
		nome     string
		conteudo string
	}{
		{"deve recusar conteudo que nao e JSON", "nao e json"},
		{"deve recusar versao desconhecida", `{"idEvento":"0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f","tipo":"video.enviado","versao":2,"dados":{}}`},
		{"deve recusar envelope sem tipo", `{"idEvento":"0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f","versao":1,"dados":{}}`},
		{"deve recusar envelope sem idEvento", `{"tipo":"video.enviado","versao":1,"dados":{}}`},
		{"deve recusar envelope sem dados", `{"idEvento":"0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f","tipo":"video.enviado","versao":1}`},
		{"deve recusar idEvento que nao e UUID", `{"idEvento":"abc","tipo":"video.enviado","versao":1,"dados":{}}`},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			if _, erro := Decodificar([]byte(caso.conteudo)); !errors.Is(erro, ErroEnvelopeInvalido) {
				t.Fatalf("esperava ErroEnvelopeInvalido, recebeu %v", erro)
			}
		})
	}

	t.Run("deve recusar dados com tipo de campo errado", func(t *testing.T) {
		envelope, erro := Decodificar([]byte(`{"idEvento":"0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f","tipo":"video.processando","versao":1,"dados":{"idVideo":"0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30","tentativa":"um"}}`))
		if erro != nil {
			t.Fatalf("decodificar: %v", erro)
		}
		var processando VideoProcessando
		if erro := envelope.LerDados(&processando); !errors.Is(erro, ErroEnvelopeInvalido) || !strings.Contains(erro.Error(), TipoVideoProcessando) {
			t.Fatalf("esperava ErroEnvelopeInvalido com o tipo, recebeu %v", erro)
		}
	})
}
