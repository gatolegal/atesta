// Package sideb é o conector da Certidão Única de Débitos do Estado de São
// Paulo, da Sefaz e da PGE (débitos inscritos e não inscritos em dívida ativa).
//
// Análise do portal (12/2026): https://www4.fazenda.sp.gov.br/SIDEB. Desde
// 14/10/2026 substitui as certidões separadas da Sefaz e da PGE. "Emitir eCND"
// leva ao login gov.br (prata ou ouro).
//
// Da maior automação para a menor: o login é pessoal, então servidor, captcha no
// Atesta e chamada pelo navegador ficam fora, e as telas do login impedem abrir a
// emissão já preenchida. Resta copiar e colar.
//
// Nas perguntas frequentes da Sefaz: qualquer interessado com gov.br emite, para
// si ou para terceiro, sem procuração; a empresa é informada pelo CNPJ base; o
// sistema para de madrugada; o Relatório de Pendências, esse sim, só abre para o
// titular ou procurador. Validade de 90 dias (Resolução Conjunta SFP/PGE 1/2026).
//
// Não testado: as telas depois do login, o formato aceito no CNPJ base e a
// entrega do PDF.
package sideb

import (
	"context"
	"strings"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

const CodigoConector = "sp-debitos"

// Conector implementa aplicacao.ConectorPorLink.
type Conector struct{ urlBase string }

// Novo cria o conector.
func Novo(urlBase string) *Conector { return &Conector{urlBase: strings.TrimRight(urlBase, "/")} }

func (c *Conector) Codigo() string { return CodigoConector }
func (c *Conector) Nome() string {
	return "Certidão Única de Débitos do Estado de São Paulo (Sefaz e PGE)"
}
func (c *Conector) NomeCurto() string              { return "Débitos estaduais · Sefaz/PGE-SP" }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *Conector) Observacao() string {
	return "exige a sua conta gov.br, nível prata ou ouro, e serve para consultar outras pessoas e empresas. A certidão não vai no e-mail do Atesta."
}

// Roteiro não leva o documento na URL: ela ficaria no histórico do navegador.
func (c *Conector) Roteiro(cons consultado.Consultado) aplicacao.RoteiroPortal {
	colar := "Informe a raiz do CNPJ da empresa (os 8 primeiros caracteres) e emita."
	if cons.Documento.EhPessoaFisica() {
		colar = "Informe o CPF de quem você está consultando, não o seu, e emita."
	}
	return aplicacao.RoteiroPortal{
		URL: c.urlBase + "/SIDEB/CertidaoNegativaDebitos", Orgao: "a Sefaz",
		Passos: []string{
			"No menu, toque em Emitir eCND e entre com a sua conta gov.br, nível prata ou ouro.",
			colar,
			"Guarde o PDF da certidão.",
		},
		Aviso:    "Se a certidão não sair, há pendência: só o titular ou um procurador vê o relatório. O sistema não funciona de madrugada.",
		RaizCNPJ: true,
	}
}

// Emitir existe só para cumprir a interface: o portal exige gov.br.
func (c *Conector) Emitir(context.Context, consultado.Consultado, aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	return certidao.Certidao{}, aplicacao.ErrSoNoPortal
}
