package sideb_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/conectores/sideb"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

// Risco: o advogado emitir a própria certidão depois de entrar com gov.br, colar
// o CNPJ inteiro onde só cabe a raiz, ou o documento ir parar na URL.
func TestRoteiro_DocumentoCertoEURLSemDados(t *testing.T) {
	for documento, quer := range map[string]string{"529.982.247-25": "não o seu", "33.000.167/0001-01": "raiz do CNPJ"} {
		c, err := consultado.Novo(documento)
		if err != nil {
			t.Fatal(err)
		}
		r := sideb.Novo("https://sefaz.exemplo/").Roteiro(c)
		if r.URL != "https://sefaz.exemplo/SIDEB/CertidaoNegativaDebitos" || !r.RaizCNPJ {
			t.Errorf("%s: roteiro = %+v", documento, r)
		}
		if passos := strings.Join(r.Passos, "\n"); !strings.Contains(passos, quer) {
			t.Errorf("%s: passos sem %q:\n%s", documento, quer, passos)
		}
	}
}

// Risco: o servidor tentar emitir em um portal que exige a pessoa.
func TestConector_NuncaPeloServidor(t *testing.T) {
	c := sideb.Novo("https://sefaz.exemplo")
	if c.Desafio() != aplicacao.EmissaoNoPortal {
		t.Errorf("Desafio = %v; esperado EmissaoNoPortal", c.Desafio())
	}
	if _, err := c.Emitir(context.Background(), consultado.Consultado{}, aplicacao.RespostaDesafio{}); !errors.Is(err, aplicacao.ErrSoNoPortal) {
		t.Errorf("Emitir = %v; esperado ErrSoNoPortal", err)
	}
}
