package tjsp_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/conectores/tjsp"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

func consultar(t *testing.T, documento string) consultado.Consultado {
	t.Helper()
	c, err := consultado.Novo(documento)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Risco: abrir o pedido com o modelo ou o tipo de pessoa errado (certidão
// trocada), ou o documento ir parar na URL.
func TestSAJ_LinkEscolheModeloEPessoaSemDados(t *testing.T) {
	for _, caso := range []struct {
		c                         *tjsp.Conector
		documento, modelo, pessoa string
		lidos                     string
	}{
		{tjsp.NovoCivel("https://saj.exemplo/"), "529.982.247-25", "52", "F", "[nome rg]"},
		{tjsp.NovoCivel("https://saj.exemplo"), "33.000.167/0001-01", "52", "J", "[nome]"},
		{tjsp.NovoCriminal("https://saj.exemplo"), "529.982.247-25", "6", "F", "[nome rg mae nascimento]"},
		{tjsp.NovoCriminal("https://saj.exemplo"), "33.000.167/0001-01", "6", "J", "[nome]"},
	} {
		r := caso.c.Roteiro(consultar(t, caso.documento))
		u, err := url.Parse(r.URL)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Host != "saj.exemplo" || u.Path != "/sco/abrirCadastro.do" || len(q) != 2 || q.Get("entity.cdModelo") != caso.modelo || q.Get("entity.tpPessoa") != caso.pessoa {
			t.Errorf("%s %s: URL = %s", caso.c.Codigo(), caso.documento, r.URL)
		}
		if fmt.Sprint(r.Lidos) != caso.lidos || !r.PedeEmail {
			t.Errorf("%s %s: o que copiar = %+v", caso.c.Codigo(), caso.documento, r)
		}
		if strings.Contains(strings.Join(r.Passos, " "), "RG") != (caso.pessoa == "F") {
			t.Errorf("%s %s: orientação errada sobre o RG", caso.c.Codigo(), caso.documento)
		}
	}
}

// Risco: o advogado entregar só a do SAJ, que o tribunal considera incompleta,
// esperar um anexo que não vem, ou preencher o eproc com os próprios dados depois
// de entrar com gov.br.
func TestRoteiros_AvisamDoComplementoEDeQuemSaoOsDados(t *testing.T) {
	cons := consultar(t, "529.982.247-25")
	for _, c := range []*tjsp.Conector{tjsp.NovoCivel("https://saj.exemplo"), tjsp.NovoCriminal("https://saj.exemplo")} {
		if r := c.Roteiro(cons); !strings.Contains(r.Aviso, "eproc") {
			t.Errorf("%s: aviso não fala do eproc: %q", c.Codigo(), r.Aviso)
		} else if !strings.Contains(strings.Join(r.Passos, " "), "sem anexo. A certidão fica pronta em até 5 dias") {
			t.Errorf("%s: passos não dizem como a certidão chega: %q", c.Codigo(), r.Passos)
		}
	}
	if r := tjsp.NovoEproc("https://eproc.exemplo").Roteiro(cons); r.URL != "https://eproc.exemplo/" || !strings.Contains(strings.Join(r.Passos, " "), "não os seus") {
		t.Errorf("eproc: %+v", r)
	}
}

// Risco: o servidor tentar emitir em um portal que exige a pessoa.
func TestConector_NuncaPeloServidor(t *testing.T) {
	c := tjsp.NovoCivel("https://saj.exemplo")
	if c.Desafio() != aplicacao.EmissaoNoPortal {
		t.Errorf("Desafio = %v; esperado EmissaoNoPortal", c.Desafio())
	}
	if _, err := c.Emitir(context.Background(), consultado.Consultado{}, aplicacao.RespostaDesafio{}); !errors.Is(err, aplicacao.ErrSoNoPortal) {
		t.Errorf("Emitir = %v; esperado ErrSoNoPortal", err)
	}
}
