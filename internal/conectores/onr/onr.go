// Package onr é o conector da Pesquisa Nacional de Bens, do RI Digital (Operador
// Nacional do Registro de Imóveis): imóveis ligados a um CPF ou CNPJ.
//
// Análise do portal (12/2026): https://www.ridigital.org.br/PO/DefaultPO.aspx
// apresenta o serviço; a consulta exige conta e é paga, com emolumentos por
// estado. O login e o pagamento são do advogado, então nenhum nível acima de
// copiar e colar serve, e o Atesta não toca no pagamento.
//
// Nas páginas do ONR: a pesquisa não tem o valor legal de uma certidão, e um
// resultado não prova que a pessoa ainda é dona do imóvel. A certidão da matrícula
// é outro pedido, no mesmo site.
//
// A CNIB (indisponibilidade de bens), do mesmo operador, ficou de fora: ela só
// mostra o CPF ou CNPJ do próprio titular, com certificado digital.
//
// Não testado: as telas depois do login, o preço e a entrega do resultado.
package onr

import (
	"context"
	"strings"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

const CodigoConector = "onr-bens"

// Conector implementa aplicacao.ConectorPorLink.
type Conector struct{ urlBase string }

// Novo cria o conector.
func Novo(urlBase string) *Conector { return &Conector{urlBase: strings.TrimRight(urlBase, "/")} }

func (c *Conector) Codigo() string                 { return CodigoConector }
func (c *Conector) Nome() string                   { return "Pesquisa Nacional de Bens (Registro de Imóveis)" }
func (c *Conector) NomeCurto() string              { return "Imóveis · RI Digital" }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *Conector) Observacao() string {
	return "é paga, por estado, e exige conta no RI Digital. É uma pesquisa, não uma certidão. O resultado não vai no e-mail do Atesta."
}

// Roteiro não leva o documento na URL: ela ficaria no histórico do navegador.
func (c *Conector) Roteiro(cons consultado.Consultado) aplicacao.RoteiroPortal {
	return aplicacao.RoteiroPortal{
		URL: c.urlBase + "/PO/DefaultPO.aspx", Orgao: "o RI Digital",
		Passos: []string{
			"Toque em Consultar agora e entre com a sua conta.",
			"Informe o " + cons.Documento.Tipo().String() + " e escolha os estados.",
			"Confira o preço antes de pagar. Depois, guarde o resultado.",
		},
		Aviso: "Pesquisa paga por você, direto ao RI Digital. Ela não vale como certidão e pode trazer imóveis que já foram vendidos: para confirmar, peça a certidão da matrícula.",
	}
}

// Emitir existe só para cumprir a interface: o portal exige conta e pagamento.
func (c *Conector) Emitir(context.Context, consultado.Consultado, aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	return certidao.Certidao{}, aplicacao.ErrSoNoPortal
}
