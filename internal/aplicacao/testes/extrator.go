package testes

import (
	"context"

	"github.com/gatolegal/atesta/internal/aplicacao"
)

// ExtratorFalso devolve sempre os mesmos dados (ou o erro).
type ExtratorFalso struct {
	Dados    aplicacao.DadosExtraidos
	Erro     error
	Chamadas int
}

func (e *ExtratorFalso) Extrair(context.Context, aplicacao.Arquivo) (aplicacao.DadosExtraidos, error) {
	e.Chamadas++
	return e.Dados, e.Erro
}
