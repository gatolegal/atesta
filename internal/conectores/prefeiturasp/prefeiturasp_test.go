package prefeiturasp_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/conectores/prefeiturasp"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

// Risco: o advogado emitir a certidão de IPTU no lugar da mobiliária, colar o
// CPF com CNPJ escolhido, ou o documento ir parar na URL.
func TestRoteiro_TipoCertoEURLSemDados(t *testing.T) {
	for documento, pessoaFisica := range map[string]bool{"529.982.247-25": true, "33.000.167/0001-01": false} {
		c, err := consultado.Novo(documento)
		if err != nil {
			t.Fatal(err)
		}
		r := prefeiturasp.Novo("https://pmsp.exemplo/").Roteiro(c)
		if want := "https://pmsp.exemplo/certidoes/forms_anonimo/frmConsultaEmissaoCertificado.aspx"; r.URL != want {
			t.Errorf("URL = %q; esperado %q", r.URL, want)
		}
		passos := strings.Join(r.Passos, "\n")
		if !strings.Contains(passos, "Certidão Tributária Mobiliária") {
			t.Errorf("passos não dizem o tipo de certidão:\n%s", passos)
		}
		if strings.Contains(passos, "troque CNPJ por CPF") != pessoaFisica {
			t.Errorf("%s: orientação errada sobre o documento:\n%s", documento, passos)
		}
	}
}

// Risco: o servidor tentar emitir em um portal que recusa programas.
func TestConector_NuncaPeloServidor(t *testing.T) {
	c := prefeiturasp.Novo("https://pmsp.exemplo")
	if c.Desafio() != aplicacao.EmissaoNoPortal {
		t.Errorf("Desafio = %v; esperado EmissaoNoPortal", c.Desafio())
	}
	if _, err := c.Emitir(context.Background(), consultado.Consultado{}, aplicacao.RespostaDesafio{}); !errors.Is(err, aplicacao.ErrSoNoPortal) {
		t.Errorf("Emitir = %v; esperado ErrSoNoPortal", err)
	}
}
