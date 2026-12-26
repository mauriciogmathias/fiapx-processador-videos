// Package areatrabalho cria, para cada video, uma pasta temporaria onde ficam o original, os
// frames e o zip, e a apaga no fim.
package areatrabalho

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// prefixoPasta identifica as pastas do processador na pasta base, que pode ser a temporaria do
// sistema: so o que comeca com ele e apagado na partida.
const prefixoPasta = "fiapx-processador-video-"

type AreaTrabalho struct {
	pastaBase   string
	registrador *slog.Logger
}

func NovaAreaTrabalho(pastaBase string, registrador *slog.Logger) *AreaTrabalho {
	return &AreaTrabalho{pastaBase: pastaBase, registrador: registrador}
}

// ApagarSobras remove as pastas de um processo que caiu no meio de um video: o container
// reiniciado mantem o disco, e quedas repetidas o encheriam. Deve rodar antes do consumo, e cada
// replica precisa da propria pasta base.
func (areaTrabalho *AreaTrabalho) ApagarSobras() error {
	entradas, erro := os.ReadDir(areaTrabalho.pastaBase)
	if erro != nil {
		return fmt.Errorf("ler a pasta base de trabalho: %w", erro)
	}
	for _, entrada := range entradas {
		if entrada.IsDir() && strings.HasPrefix(entrada.Name(), prefixoPasta) {
			areaTrabalho.registrador.Info("apagando a sobra de um processamento interrompido", "pasta", entrada.Name())
			areaTrabalho.LiberarPasta(filepath.Join(areaTrabalho.pastaBase, entrada.Name()))
		}
	}
	return nil
}

// CriarPasta usa um nome aleatorio, entao duas mensagens nunca dividem a mesma pasta.
func (areaTrabalho *AreaTrabalho) CriarPasta() (string, error) {
	pasta, erro := os.MkdirTemp(areaTrabalho.pastaBase, prefixoPasta)
	if erro != nil {
		return "", fmt.Errorf("criar a pasta de trabalho: %w", erro)
	}
	return pasta, nil
}

func (areaTrabalho *AreaTrabalho) LiberarPasta(caminho string) {
	if erro := os.RemoveAll(caminho); erro != nil {
		areaTrabalho.registrador.Warn("falha ao apagar a pasta de trabalho", "pasta", caminho, "erro", erro)
	}
}
