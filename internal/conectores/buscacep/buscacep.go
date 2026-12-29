// Package buscacep é o conector da Busca CEP, do Colégio Notarial do Brasil:
// escrituras e procurações ligadas a um CPF ou CNPJ (CEP é a Central de
// Escrituras e Procurações, não o código postal).
//
// Análise do portal (12/2026): https://www.buscacep.org.br exige certificado
// digital (ICP-Brasil ou notarizado) e cobra por consulta, com créditos comprados
// antes: R$ 21,54 em 29/12/2026. O login e o pagamento são do advogado, então
// nenhum nível acima de copiar e colar serve, e o Atesta não toca no pagamento.
// O site recusa programas (403).
//
// Na página do serviço: reúne atos desde 1º/01/2006, e a certidão de cada ato é
// pedida ao cartório que o lavrou. Testamentos não aparecem.
//
// Não testado: as telas depois do login e a entrega do resultado.
package buscacep

import (
	"context"
	"strings"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

const CodigoConector = "cnb-cep"

// Conector implementa aplicacao.ConectorPorLink.
type Conector struct{ urlBase string }

// Novo cria o conector.
func Novo(urlBase string) *Conector { return &Conector{urlBase: strings.TrimRight(urlBase, "/")} }

func (c *Conector) Codigo() string { return CodigoConector }
func (c *Conector) Nome() string {
	return "Busca de escrituras e procurações (Colégio Notarial do Brasil)"
}
func (c *Conector) NomeCurto() string              { return "Escrituras e procurações · CNB" }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *Conector) Observacao() string {
	return "é paga por consulta e exige certificado digital. Mostra os atos em cartório desde 2006, mas não é uma certidão. O resultado não vai no e-mail do Atesta."
}

// Roteiro não leva o documento na URL: ela ficaria no histórico do navegador.
func (c *Conector) Roteiro(cons consultado.Consultado) aplicacao.RoteiroPortal {
	return aplicacao.RoteiroPortal{
		URL: c.urlBase + "/", Orgao: "a Busca CEP",
		Passos: []string{
			"Acesse a Busca CEP com o seu certificado digital.",
			"Se faltar saldo, compre créditos. Confira o preço antes de pagar.",
			"Pesquise pelo " + cons.Documento.Tipo().String() + " e guarde o resultado.",
		},
		Aviso: "Busca paga por você, direto ao Colégio Notarial (R$ 21,54 por consulta em dezembro de 2026). Ela não vale como certidão: a de cada ato é pedida ao cartório.",
	}
}

// Emitir existe só para cumprir a interface: o portal exige certificado digital e pagamento.
func (c *Conector) Emitir(context.Context, consultado.Consultado, aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	return certidao.Certidao{}, aplicacao.ErrSoNoPortal
}
