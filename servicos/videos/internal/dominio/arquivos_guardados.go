package dominio

import (
	"errors"
	"path"
	"strings"
	"time"
	"uuid"
)

var (
	ErroVideoNaoConcluido = errors.New("o video ainda nao esta concluido")
	// ErroArquivoExpirado indica que a retencao ja apagou o zip (RL15): a API responde 410.
	ErroArquivoExpirado = errors.New("o arquivo do video expirou")
)

const (
	extensaoZip = ".zip"
	// Usado quando o nome enviado e so a extensao, como ".mp4".
	nomeZipPadrao = "frames.zip"
)

// VerificarDownloadDisponivel so libera o zip de um video CONCLUIDO cujos arquivos ainda nao
// expiraram (RF03, RL15).
func (video Video) VerificarDownloadDisponivel() error {
	if video.Status != StatusConcluido {
		return ErroVideoNaoConcluido
	}
	if video.ArquivosExpirados() {
		return ErroArquivoExpirado
	}
	return nil
}

// NomeArquivoDownload troca a extensao do video enviado por .zip.
func (video Video) NomeArquivoDownload() string {
	nomeSemExtensao := strings.TrimSuffix(video.NomeArquivo, path.Ext(video.NomeArquivo))
	if nomeSemExtensao == "" {
		return nomeZipPadrao
	}
	return nomeSemExtensao + extensaoZip
}

// MontarChaveObjetoZip segue a chave fixa que o processador usa (docs/contratos/modelo-de-dados.md).
func MontarChaveObjetoZip(identificador uuid.UUID) string {
	return "zips/" + identificador.String() + extensaoZip
}

// ChavesObjetosGuardados lista o que ainda pode estar no armazenamento: o original, se nao foi
// apagado, e o zip, se nao expirou. No video com ERRO, o zip pode ter sido gravado pelo
// processador sem o resultado chegar aqui (publicacao esgotada ou atrasada); apagar um objeto
// inexistente nao falha, entao a chave fixa entra sempre (RL15).
func (video Video) ChavesObjetosGuardados() []string {
	if video.ArquivosExpirados() {
		return nil
	}
	var chaves []string
	if video.VideoOriginalApagadoEm.IsZero() {
		chaves = append(chaves, video.ChaveObjetoVideo)
	}
	switch {
	case video.ChaveObjetoZip != "":
		chaves = append(chaves, video.ChaveObjetoZip)
	case video.Status == StatusErro:
		chaves = append(chaves, MontarChaveObjetoZip(video.Identificador))
	}
	return chaves
}

func (video *Video) MarcarVideoOriginalApagado(agora time.Time) bool {
	if !video.VideoOriginalApagadoEm.IsZero() {
		return false
	}
	video.VideoOriginalApagadoEm = agora
	return true
}

// MarcarArquivosExpirados registra que a retencao apagou tudo o que estava guardado. O status
// nao muda: CONCLUIDO e ERRO continuam finais (RL06, RL16).
func (video *Video) MarcarArquivosExpirados(agora time.Time) bool {
	if video.ArquivosExpirados() {
		return false
	}
	video.ArquivosExpiradosEm = agora
	video.MarcarVideoOriginalApagado(agora)
	return true
}
