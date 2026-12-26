// Package migracoes embute no binario as migracoes SQL do schema autenticacao (ADR 0012).
package migracoes

import "embed"

//go:embed *.sql
var Arquivos embed.FS
