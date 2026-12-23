// Package servidorhttp cria o servidor HTTP de cada servico, com tempos maximos contra conexoes
// lentas, registro das requisicoes e desligamento gracioso ao receber o sinal de parada.
package servidorhttp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const (
	// Protege contra clientes que abrem a conexao e enviam o cabecalho devagar (slowloris).
	tempoMaximoLeituraCabecalho = 10 * time.Second
	tempoMaximoConexaoOciosa    = 60 * time.Second
)

type Configuracao struct {
	Endereco           string
	TempoMaximoLeitura time.Duration
	TempoMaximoEscrita time.Duration
}

func NovoServidor(configuracao Configuracao, manipulador http.Handler, registrador *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              configuracao.Endereco,
		Handler:           manipulador,
		ReadHeaderTimeout: tempoMaximoLeituraCabecalho,
		ReadTimeout:       configuracao.TempoMaximoLeitura,
		WriteTimeout:      configuracao.TempoMaximoEscrita,
		IdleTimeout:       tempoMaximoConexaoOciosa,
		ErrorLog:          slog.NewLogLogger(registrador.Handler(), slog.LevelWarn),
	}
}

// ExecutarAteEncerramento atende requisicoes ate o contexto ser cancelado (sinal de parada) e
// entao espera as requisicoes em andamento terminarem, ate o tempo maximo de encerramento.
func ExecutarAteEncerramento(contexto context.Context, servidor *http.Server, tempoMaximoEncerramento time.Duration) error {
	ouvinte, erro := net.Listen("tcp", servidor.Addr)
	if erro != nil {
		return fmt.Errorf("abrir a porta %s: %w", servidor.Addr, erro)
	}
	return atenderAteEncerramento(contexto, servidor, ouvinte, tempoMaximoEncerramento)
}

// atenderAteEncerramento recebe a porta ja aberta, para os testes saberem em qual endereco o
// servidor esta atendendo.
func atenderAteEncerramento(contexto context.Context, servidor *http.Server, ouvinte net.Listener, tempoMaximoEncerramento time.Duration) error {
	erroServidor := make(chan error, 1)
	go func() {
		erroServidor <- servidor.Serve(ouvinte)
	}()

	select {
	case erro := <-erroServidor:
		return fmt.Errorf("servidor HTTP parou: %w", erro)
	case <-contexto.Done():
	}

	// O contexto recebido ja foi cancelado: usado direto, o Shutdown cortaria as requisicoes em
	// andamento em vez de esperar por elas.
	contextoEncerramento, cancelar := context.WithTimeout(context.WithoutCancel(contexto), tempoMaximoEncerramento)
	defer cancelar()
	if erro := servidor.Shutdown(contextoEncerramento); erro != nil {
		return fmt.Errorf("encerrar servidor HTTP: %w", erro)
	}
	if erro := <-erroServidor; !errors.Is(erro, http.ErrServerClosed) {
		return fmt.Errorf("servidor HTTP parou: %w", erro)
	}
	return nil
}

// As sondas do orquestrador chamam estas rotas a cada poucos segundos: no nivel Info, elas
// esconderiam o trafego real nos logs.
var caminhosSondas = map[string]bool{"/saude": true, "/metricas": true}

// RegistrarRequisicoes grava metodo, caminho, status e duracao de cada requisicao. Nunca grava
// a query string, os cabecalhos nem o corpo, que podem levar senha ou token (ADR 0016).
func RegistrarRequisicoes(registrador *slog.Logger, proximo http.Handler) http.Handler {
	return http.HandlerFunc(func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		inicio := time.Now()
		escritorComStatus := &escritorQueGuardaStatus{ResponseWriter: escritorResposta, codigoStatus: http.StatusOK}
		proximo.ServeHTTP(escritorComStatus, requisicao)
		nivelRegistro := slog.LevelInfo
		if caminhosSondas[requisicao.URL.Path] {
			nivelRegistro = slog.LevelDebug
		}
		registrador.Log(requisicao.Context(), nivelRegistro, "requisicao atendida",
			"metodo", requisicao.Method,
			"caminho", requisicao.URL.Path,
			"status", escritorComStatus.codigoStatus,
			"duracaoMs", time.Since(inicio).Milliseconds(),
		)
	})
}

type escritorQueGuardaStatus struct {
	http.ResponseWriter
	codigoStatus int
}

func (escritor *escritorQueGuardaStatus) WriteHeader(codigoStatus int) {
	escritor.codigoStatus = codigoStatus
	escritor.ResponseWriter.WriteHeader(codigoStatus)
}

// Unwrap permite que http.ResponseController alcance o escritor original.
func (escritor *escritorQueGuardaStatus) Unwrap() http.ResponseWriter {
	return escritor.ResponseWriter
}
