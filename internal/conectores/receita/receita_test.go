package receita_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/conectores/receita"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

// Risco: o advogado cair no formulário errado (pessoa física ou jurídica), a
// data de nascimento ser pedida para empresa, ou o documento ir parar na URL.
func TestRoteiro_FormularioCertoEURLSemDados(t *testing.T) {
	for documento, pessoaFisica := range map[string]bool{"529.982.247-25": true, "33.000.167/0001-01": false} {
		c, err := consultado.Novo(documento)
		if err != nil {
			t.Fatal(err)
		}
		r := receita.Novo("https://receita.exemplo/").Roteiro(c)
		if want := "https://receita.exemplo/servico/certidoes/"; r.URL != want {
			t.Errorf("URL = %q; esperado %q", r.URL, want)
		}
		passos := strings.Join(r.Passos, "\n")
		if strings.Contains(passos, "Pessoa Física") != pessoaFisica || strings.Contains(passos, "Pessoa Jurídica") == pessoaFisica {
			t.Errorf("%s: formulário errado:\n%s", documento, passos)
		}
		if slices.Contains(r.Lidos, aplicacao.LidoNascimento) != pessoaFisica || strings.Contains(passos, "nascimento") != pessoaFisica {
			t.Errorf("%s: Lidos = %v:\n%s", documento, r.Lidos, passos)
		}
	}
}

// Risco: o servidor tentar emitir em um portal que exige captcha próprio.
func TestConector_NuncaPeloServidor(t *testing.T) {
	c := receita.Novo("https://receita.exemplo")
	if c.Desafio() != aplicacao.EmissaoNoPortal {
		t.Errorf("Desafio = %v; esperado EmissaoNoPortal", c.Desafio())
	}
	if _, err := c.Emitir(context.Background(), consultado.Consultado{}, aplicacao.RespostaDesafio{}); !errors.Is(err, aplicacao.ErrSoNoPortal) {
		t.Errorf("Emitir = %v; esperado ErrSoNoPortal", err)
	}
}
