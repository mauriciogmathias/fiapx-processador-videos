package enviadorsmtp

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento/rastreamentoteste"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/dominio"
)

var (
	momentoTeste   = time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	remetenteTeste = mail.Address{Name: "FIAP X", Address: "nao-responda@fiapx.example"}
)

func montarEmail() dominio.Email {
	return dominio.Email{
		Identificador: uuid.MustParse("0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f"),
		Destinatario:  "maria@exemplo.com",
		Assunto:       "Não foi possível processar o seu vídeo",
		Texto:         "Olá, maria!\n\nNão foi possível processar o vídeo \"aula de introdução à computação com um nome bem comprido.mp4\".\n",
	}
}

func montarEnviador(t *testing.T, configuracao Configuracao) (*EnviadorSmtp, *bytes.Buffer) {
	t.Helper()
	configuracao.Remetente = remetenteTeste
	if configuracao.TempoMaximo == 0 {
		configuracao.TempoMaximo = 5 * time.Second
	}
	var log bytes.Buffer
	enviador, erro := NovoEnviadorSmtp(configuracao, slog.New(slog.NewTextHandler(&log, nil)), func() time.Time { return momentoTeste })
	if erro != nil {
		t.Fatal(erro)
	}
	return enviador, &log
}

func TestEnviar(t *testing.T) {
	t.Run("deve entregar ao destinatario um e-mail legivel, com acentos (RF08)", func(t *testing.T) {
		servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{})
		enviador, _ := montarEnviador(t, Configuracao{Endereco: servidor.endereco(), EnderecoSemTls: servidor.endereco()})
		if erro := enviador.Enviar(context.Background(), montarEmail()); erro != nil {
			t.Fatal(erro)
		}
		servidor.esperarFimSemErro(t)
		if !slices.Contains(servidor.comandos, "MAIL FROM:<nao-responda@fiapx.example>") || !slices.Contains(servidor.comandos, "RCPT TO:<maria@exemplo.com>") {
			t.Fatalf("comandos inesperados: %q", servidor.comandos)
		}
		conferirMensagem(t, servidor.mensagem)
	})

	t.Run("deve usar TLS e so depois autenticar quando o servidor oferece STARTTLS", func(t *testing.T) {
		certificado, certificadosConfiaveis := obterCertificadoTeste(t)
		servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{certificado: &certificado})
		enviador, _ := montarEnviador(t, Configuracao{Endereco: servidor.endereco(), Usuario: "fiapx", Senha: "senha-de-teste"})
		enviador.certificadosConfiaveis = certificadosConfiaveis
		if erro := enviador.Enviar(context.Background(), montarEmail()); erro != nil {
			t.Fatal(erro)
		}
		servidor.esperarFimSemErro(t)
		credencial := "AUTH PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00fiapx\x00senha-de-teste"))
		posicaoTls, posicaoCredencial := slices.Index(servidor.comandos, "STARTTLS"), slices.Index(servidor.comandos, credencial)
		if !servidor.comTls || posicaoTls < 0 || posicaoCredencial < posicaoTls {
			t.Fatalf("comTls=%v comandos=%q", servidor.comTls, servidor.comandos)
		}
	})

	t.Run("deve usar TLS quando o servidor oferece, mesmo no endereco liberado sem TLS", func(t *testing.T) {
		certificado, certificadosConfiaveis := obterCertificadoTeste(t)
		servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{certificado: &certificado})
		enviador, _ := montarEnviador(t, Configuracao{Endereco: servidor.endereco(), EnderecoSemTls: servidor.endereco()})
		enviador.certificadosConfiaveis = certificadosConfiaveis
		if erro := enviador.Enviar(context.Background(), montarEmail()); erro != nil {
			t.Fatal(erro)
		}
		servidor.esperarFimSemErro(t)
		if !servidor.comTls {
			t.Fatalf("esperava uma conversa com TLS: %q", servidor.comandos)
		}
	})

	t.Run("deve recusar um servidor com certificado que nao e confiavel", func(t *testing.T) {
		certificado, _ := obterCertificadoTeste(t)
		servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{certificado: &certificado})
		enviador, _ := montarEnviador(t, Configuracao{Endereco: servidor.endereco(), Usuario: "fiapx", Senha: "senha-de-teste"})
		if erro := enviador.Enviar(context.Background(), montarEmail()); erro == nil || !strings.Contains(erro.Error(), "TLS") {
			t.Fatalf("esperava erro de TLS, recebeu %v", erro)
		}
	})

	t.Run("nao deve falhar se a conversa cai depois de o e-mail ser aceito, para nao enviar de novo", func(t *testing.T) {
		servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{respostas: map[string]string{"QUIT": "421 caindo"}})
		enviador, log := montarEnviador(t, Configuracao{Endereco: servidor.endereco(), EnderecoSemTls: servidor.endereco()})
		if erro := enviador.Enviar(context.Background(), montarEmail()); erro != nil {
			t.Fatal(erro)
		}
		if !strings.Contains(log.String(), "ja foi aceito") {
			t.Fatalf("o log devia registrar a queda: %q", log)
		}
	})
}

func TestEnviarComFalha(t *testing.T) {
	recusas := map[string]map[string]string{
		"deve falhar quando o servidor recusa o remetente":    {"MAIL": "550 remetente recusado"},
		"deve falhar quando o servidor recusa o destinatario": {"RCPT": "550 <maria@exemplo.com> caixa inexistente"},
		"deve falhar quando o servidor recusa o envio":        {"DATA": "451 <maria@exemplo.com> tente depois"},
		"deve falhar quando o servidor recusa a mensagem":     {"FIM": "452 <maria@exemplo.com> sem espaco"},
	}
	for nome, respostas := range recusas {
		t.Run(nome, func(t *testing.T) {
			servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{respostas: respostas})
			enviador, _ := montarEnviador(t, Configuracao{Endereco: servidor.endereco(), EnderecoSemTls: servidor.endereco()})
			gravador := rastreamentoteste.GravarTrechos(t)
			erro := enviador.Enviar(context.Background(), montarEmail())
			if erro == nil {
				t.Fatal("esperava erro")
			}
			if trechos := gravador.Encerrados(); len(trechos) != 1 || !trechos[0].Falhou {
				t.Fatalf("a falha nao aparece no rastro (RL21): %+v", trechos)
			}
			if strings.Contains(erro.Error(), "maria@exemplo.com") {
				t.Fatalf("o erro vai para o log e nao pode ter o e-mail (ADR 0016): %v", erro)
			}
		})
	}

	t.Run("deve desistir no tempo maximo quando o servidor aceita a conexao e nao responde", func(t *testing.T) {
		servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{mudo: true})
		enviador, _ := montarEnviador(t, Configuracao{Endereco: servidor.endereco(), TempoMaximo: 200 * time.Millisecond})
		inicio := time.Now()
		if erro := enviador.Enviar(context.Background(), montarEmail()); erro == nil || time.Since(inicio) > 2*time.Second {
			t.Fatalf("erro=%v duracao=%s", erro, time.Since(inicio))
		}
	})

	t.Run("deve respeitar o prazo do contexto quando ele vence antes do tempo maximo", func(t *testing.T) {
		servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{mudo: true})
		enviador, _ := montarEnviador(t, Configuracao{Endereco: servidor.endereco()})
		contexto, cancelar := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancelar()
		inicio := time.Now()
		if erro := enviador.Enviar(contexto, montarEmail()); erro == nil || time.Since(inicio) > 2*time.Second {
			t.Fatalf("erro=%v duracao=%s", erro, time.Since(inicio))
		}
	})

	t.Run("deve falhar quando o servidor esta fora do ar", func(t *testing.T) {
		enderecoFechado := "127.0.0.1:1"
		enviador, _ := montarEnviador(t, Configuracao{Endereco: enderecoFechado})
		if erro := enviador.Enviar(context.Background(), montarEmail()); erro == nil {
			t.Fatal("esperava erro de conexao")
		}
	})

	configuracoesQueExigemTls := map[string]Configuracao{
		"nao deve enviar o e-mail quando o servidor nao oferece TLS":                                    {},
		"nao deve enviar a senha nem o e-mail quando o servidor nao oferece TLS":                        {Usuario: "fiapx", Senha: "senha-de-teste"},
		"nao deve enviar o e-mail sem TLS quando o endereco liberado e outro, como ao trocar o Mailpit": {EnderecoSemTls: "mailpit:1025"},
	}
	for nome, configuracao := range configuracoesQueExigemTls {
		t.Run(nome, func(t *testing.T) {
			servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{})
			configuracao.Endereco = servidor.endereco()
			enviador, _ := montarEnviador(t, configuracao)
			if erro := enviador.Enviar(context.Background(), montarEmail()); erro == nil || !strings.Contains(erro.Error(), "nao oferece TLS") {
				t.Fatalf("esperava erro por falta de TLS, recebeu %v", erro)
			}
			<-servidor.encerrado
			if !slices.Equal(servidor.comandos, []string{"EHLO localhost"}) || servidor.mensagem != "" {
				t.Fatalf("comandos=%q mensagem=%q", servidor.comandos, servidor.mensagem)
			}
		})
	}

	t.Run("deve informar o motivo da recusa, e nao a falta de TLS, quando o servidor recusa a apresentacao", func(t *testing.T) {
		recusa := "421 muitas conexoes"
		servidor := iniciarServidorSmtpFalso(t, &servidorSmtpFalso{respostas: map[string]string{"EHLO": recusa, "HELO": recusa}})
		enviador, _ := montarEnviador(t, Configuracao{Endereco: servidor.endereco()})
		erro := enviador.Enviar(context.Background(), montarEmail())
		if erro == nil || !strings.Contains(erro.Error(), "muitas conexoes") || strings.Contains(erro.Error(), "TLS") {
			t.Fatalf("esperava o motivo da recusa, recebeu %v", erro)
		}
	})

	t.Run("deve recusar um endereco sem porta ao montar o servico", func(t *testing.T) {
		if _, erro := NovoEnviadorSmtp(Configuracao{Endereco: "mailpit"}, slog.New(slog.DiscardHandler), time.Now); erro == nil {
			t.Fatal("esperava erro")
		}
	})
}

func conferirMensagem(t *testing.T, conteudo string) {
	t.Helper()
	mensagem, erro := mail.ReadMessage(strings.NewReader(conteudo))
	if erro != nil {
		t.Fatalf("ler a mensagem: %v\n%s", erro, conteudo)
	}
	assunto, erro := new(mime.WordDecoder).DecodeHeader(mensagem.Header.Get("Subject"))
	if erro != nil || assunto != montarEmail().Assunto {
		t.Errorf("assunto=%q erro=%v", assunto, erro)
	}
	cabecalhosEsperados := map[string]string{
		"From":       `"FIAP X" <nao-responda@fiapx.example>`,
		"To":         "<maria@exemplo.com>",
		"Date":       "Tue, 22 Dec 2026 10:00:00 +0000",
		"Message-Id": "<0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f@fiapx.example>",
	}
	for nome, esperado := range cabecalhosEsperados {
		if recebido := mensagem.Header.Get(nome); recebido != esperado {
			t.Errorf("%s: esperava %q, recebeu %q", nome, esperado, recebido)
		}
	}
	corpo, erro := io.ReadAll(quotedprintable.NewReader(mensagem.Body))
	if erro != nil {
		t.Fatalf("ler o corpo: %v", erro)
	}
	if texto := strings.ReplaceAll(string(corpo), "\r\n", "\n"); texto != montarEmail().Texto {
		t.Errorf("corpo diferente:\n%s", texto)
	}
}
