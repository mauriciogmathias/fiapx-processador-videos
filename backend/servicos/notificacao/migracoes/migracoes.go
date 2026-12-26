// Package migracoes embute no binario as migracoes SQL do schema notificacao (ADR 0012).
package migracoes

import "embed"

//go:embed *.sql
var Arquivos embed.FS
