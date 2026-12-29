package fgts_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/conectores/fgts"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

// Risco: o advogado colar o CPF com CNPJ escolhido, tomar "não encontrado" por
// certidão negativa, ou o documento ir parar na URL.
func TestRoteiro_TipoCertoAvisoEURLSemDados(t *testing.T) {
	for documento, pessoaFisica := range map[string]bool{"529.982.247-25": true, "33.000.167/0001-01": false} {
		c, err := consultado.Novo(documento)
		if err != nil {
			t.Fatal(err)
		}
		r := fgts.Novo("https://caixa.exemplo/").Roteiro(c)
		if want := "https://caixa.exemplo/"; r.URL != want {
			t.Errorf("URL = %q; esperado %q", r.URL, want)
		}
		passos := strings.Join(r.Passos, "\n")
		if strings.Contains(passos, "troque CNPJ por CPF") != pessoaFisica {
			t.Errorf("%s: orientação errada sobre o tipo de inscrição:\n%s", documento, passos)
		}
		if strings.Contains(r.Aviso, "não vale como certidão") != pessoaFisica {
			t.Errorf("%s: aviso = %q", documento, r.Aviso)
		}
		// Sem isto, o advogado espera um download que não existe.
		if !strings.Contains(passos, "Salvar como PDF") {
			t.Errorf("passos não dizem como guardar o certificado:\n%s", passos)
		}
	}
}

// Risco: o servidor tentar emitir em um portal que recusa programas.
func TestConector_NuncaPeloServidor(t *testing.T) {
	c := fgts.Novo("https://caixa.exemplo")
	if c.Desafio() != aplicacao.EmissaoNoPortal {
		t.Errorf("Desafio = %v; esperado EmissaoNoPortal", c.Desafio())
	}
	if _, err := c.Emitir(context.Background(), consultado.Consultado{}, aplicacao.RespostaDesafio{}); !errors.Is(err, aplicacao.ErrSoNoPortal) {
		t.Errorf("Emitir = %v; esperado ErrSoNoPortal", err)
	}
}
