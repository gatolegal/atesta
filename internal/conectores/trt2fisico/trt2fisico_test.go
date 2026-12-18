package trt2fisico_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/conectores/trt2fisico"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

// Risco: o tribunal pesquisar outra pessoa, ou pesquisar só parte dos
// processos, e devolver uma certidão negativa que não vale.
func TestFormulario_DocumentoEPesquisaCompleta(t *testing.T) {
	for documento, tipo := range map[string]string{"529.982.247-25": "1", "33.000.167/0001-01": "2"} {
		c, err := consultado.Novo(documento)
		if err != nil {
			t.Fatal(err)
		}
		f := trt2fisico.Novo("https://tribunal.exemplo/").Formulario(c)
		if want := "https://tribunal.exemplo/certidao_trabalhista_eletronica/public/index.php/index/solicitacao"; f.URL != want {
			t.Errorf("URL = %q; esperado %q", f.URL, want)
		}
		if f.CampoNome != "nomePesquisado" {
			t.Errorf("CampoNome = %q", f.CampoNome)
		}
		want := []aplicacao.CampoPortal{
			{Nome: "tipoDocumentoPesquisado", Valor: tipo},
			{Nome: "numeroDocumentoPesquisado", Valor: documento},
			{Nome: "jurisdicao", Valor: "0"}, // todas
			{Nome: "periodo", Valor: "1"},    // global
			{Nome: "data_inicial"}, {Nome: "data_final"},
		}
		if !reflect.DeepEqual(f.Campos, want) {
			t.Errorf("%s: campos = %+v", documento, f.Campos)
		}
	}
}

// Risco: o servidor tentar emitir em um portal que recusa programas.
func TestEmitir_NuncaPeloServidor(t *testing.T) {
	c := trt2fisico.Novo("https://tribunal.exemplo")
	if c.Desafio() != aplicacao.EmissaoNoPortal {
		t.Errorf("Desafio = %v; esperado EmissaoNoPortal", c.Desafio())
	}
	if _, err := c.Emitir(context.Background(), consultado.Consultado{}, aplicacao.RespostaDesafio{}); !errors.Is(err, aplicacao.ErrSoNoPortal) {
		t.Errorf("Emitir = %v; esperado ErrSoNoPortal", err)
	}
}
