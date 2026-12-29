package montagem_test

import (
	"slices"
	"testing"

	"github.com/gatolegal/atesta/internal/configuracao"
	"github.com/gatolegal/atesta/internal/montagem"
)

// Risco: um portal pronto ficar fora da tela, ou dois com o mesmo código (um
// some sem erro) ou com o código trocado (some de quem já o ativou).
func TestCatalogo_TemTodosOsPortais(t *testing.T) {
	cfg, err := configuracao.Carregar(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	quer := []string{
		"cjf-trf3", "cnb-cep", "fgts-crf", "onr-bens", "pmsp-mobiliaria", "receita-pgfn", "sp-debitos",
		"tjsp-civel", "tjsp-criminal", "tjsp-eproc", "trt2-fisico", "trt2-pje", "tst-cndt",
	}
	if got := montagem.Catalogo(cfg).Codigos(); !slices.Equal(got, quer) {
		t.Errorf("conectores = %v; esperado %v", got, quer)
	}
}
