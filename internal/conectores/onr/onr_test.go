package onr_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/conectores/onr"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

// Risco: o advogado pagar sem saber, ou usar a pesquisa como se fosse certidão.
func TestRoteiro_AvisaQueEPagaENaoECertidao(t *testing.T) {
	c, err := consultado.Novo("529.982.247-25")
	if err != nil {
		t.Fatal(err)
	}
	conector := onr.Novo("https://ri.exemplo/")
	r := conector.Roteiro(c)
	if r.URL != "https://ri.exemplo/PO/DefaultPO.aspx" {
		t.Errorf("URL = %q", r.URL)
	}
	if !strings.Contains(r.Aviso, "paga por você") || !strings.Contains(r.Aviso, "não vale como certidão") || !strings.Contains(conector.Observacao(), "é paga") {
		t.Errorf("sem o aviso de preço e de valor legal: %q / %q", r.Aviso, conector.Observacao())
	}
}

// Risco: o servidor tentar emitir em um portal que exige a pessoa.
func TestConector_NuncaPeloServidor(t *testing.T) {
	c := onr.Novo("https://ri.exemplo")
	if c.Desafio() != aplicacao.EmissaoNoPortal {
		t.Errorf("Desafio = %v; esperado EmissaoNoPortal", c.Desafio())
	}
	if _, err := c.Emitir(context.Background(), consultado.Consultado{}, aplicacao.RespostaDesafio{}); !errors.Is(err, aplicacao.ErrSoNoPortal) {
		t.Errorf("Emitir = %v; esperado ErrSoNoPortal", err)
	}
}
