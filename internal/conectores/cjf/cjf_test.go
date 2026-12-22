package cjf_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/conectores/cjf"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

// Risco: o advogado pedir a certidão do tribunal errado (ou com o tipo de
// documento errado), ou o CPF ir parar na URL e no histórico do navegador.
func TestRoteiro_TribunalDocumentoEURLSemDados(t *testing.T) {
	for documento, marcaCNPJ := range map[string]bool{"529.982.247-25": false, "33.000.167/0001-01": true} {
		c, err := consultado.Novo(documento)
		if err != nil {
			t.Fatal(err)
		}
		r := cjf.Novo("https://cjf.exemplo/").Roteiro(c)
		if want := "https://cjf.exemplo/#/solicitacao-certidao"; r.URL != want {
			t.Errorf("URL = %q; esperado %q", r.URL, want)
		}
		passos := strings.Join(r.Passos, "\n")
		if !strings.Contains(passos, "só o Tribunal Regional Federal da 3ª Região") {
			t.Errorf("passos não limitam o tribunal:\n%s", passos)
		}
		// O CJF recusa o segundo pedido enquanto o primeiro está em andamento.
		if !strings.Contains(passos, "só depois que a cível chegar") {
			t.Errorf("passos mandam pedir a criminal cedo demais:\n%s", passos)
		}
		if strings.Contains(passos, "Marque CNPJ") != marcaCNPJ {
			t.Errorf("%s: orientação errada sobre o tipo de documento:\n%s", documento, passos)
		}
	}
}

// Risco: o servidor tentar emitir em um portal que recusa programas, ou o
// advogado achar que a certidão vale para o país todo.
func TestConector_NuncaPeloServidorEDizACobertura(t *testing.T) {
	c := cjf.Novo("https://cjf.exemplo")
	if c.Desafio() != aplicacao.EmissaoNoPortal {
		t.Errorf("Desafio = %v; esperado EmissaoNoPortal", c.Desafio())
	}
	if _, err := c.Emitir(context.Background(), consultado.Consultado{}, aplicacao.RespostaDesafio{}); !errors.Is(err, aplicacao.ErrSoNoPortal) {
		t.Errorf("Emitir = %v; esperado ErrSoNoPortal", err)
	}
	if !strings.Contains(aplicacao.Observacao(c), "só em SP e MS") {
		t.Errorf("Observacao = %q", aplicacao.Observacao(c))
	}
}
