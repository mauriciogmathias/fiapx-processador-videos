// Package migracoes embute no binario as migracoes SQL do schema videos (RFC-003).
package migracoes

import "embed"

//go:embed *.sql
var Arquivos embed.FS
