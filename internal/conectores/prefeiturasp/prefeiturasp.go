// Package prefeiturasp é o conector da certidão conjunta de débitos de tributos
// mobiliários da Prefeitura de São Paulo (ISS, taxas e ITBI, inscritos ou não em
// dívida ativa).
//
// Análise do portal (12/2026): página ASP.NET, sem login, em
// https://duc.prefeitura.sp.gov.br/certidoes/forms_anonimo/frmConsultaEmissaoCertificado.aspx.
// Pede tipo de certidão, CPF ou CNPJ e um captcha de imagem com 4 caracteres.
//
// Da maior automação para a menor:
//
//   - servidor emite, ou captcha digitado no Atesta: o site responde a programas
//     com a verificação antirrobô da F5, e não contornamos isso;
//   - navegador do advogado chama o portal: sem CORS para outra origem;
//   - site aberto já preenchido: os campos só aparecem depois de um envio com o
//     estado cifrado da própria página, e o código dela não lê o link;
//   - copiar e colar: os campos aceitam o número com pontuação. É o que usamos.
//
// Conferido no portal, pelo navegador: aviso de cookies, rótulos, CNPJ já
// escolhido e colagem nos dois campos (simulada). Trocar CNPJ por CPF limpa o
// campo. Nas páginas da Prefeitura: a certidão sai pela raiz do CNPJ e vale para
// todos os estabelecimentos no município; com pendências, o pedido segue pelo
// DUC, com Senha Web.
//
// Fora do escopo: a certidão de IPTU é por imóvel (número SQL), não por pessoa.
//
// A emissão real funcionou em produção, com o PDF baixado (12/2026). Não testado:
// quem não tem cadastro na Prefeitura, contribuinte com pendência e CNPJ com letras.
package prefeiturasp

import (
	"context"
	"strings"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

const CodigoConector = "pmsp-mobiliaria"

// Conector implementa aplicacao.ConectorPorLink.
type Conector struct{ urlBase string }

// Novo cria o conector.
func Novo(urlBase string) *Conector { return &Conector{urlBase: strings.TrimRight(urlBase, "/")} }

func (c *Conector) Codigo() string { return CodigoConector }
func (c *Conector) Nome() string {
	return "Certidão de tributos mobiliários (Prefeitura de São Paulo)"
}
func (c *Conector) NomeCurto() string              { return "Tributos municipais · Prefeitura SP" }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *Conector) Observacao() string {
	return "cobre ISS, taxas e ITBI só da cidade de São Paulo; não inclui IPTU, que é por imóvel. Você emite no site da Prefeitura: a certidão não vai no e-mail do Atesta."
}

// Roteiro não leva o documento na URL: o site o ignora, e ela ficaria no
// histórico do navegador.
func (c *Conector) Roteiro(cons consultado.Consultado) aplicacao.RoteiroPortal {
	colar := "Em Informe o número do CNPJ, cole o CNPJ."
	aviso := "A certidão vale para todos os estabelecimentos da empresa na cidade."
	if cons.Documento.EhPessoaFisica() {
		// A troca vem antes: ela limpa o que já foi colado.
		colar = "Em Emissão de Certidão por, troque CNPJ por CPF. Depois, cole o CPF."
		aviso = "Vale só para a cidade de São Paulo."
	}
	return aplicacao.RoteiroPortal{
		URL: c.urlBase + "/certidoes/forms_anonimo/frmConsultaEmissaoCertificado.aspx", Orgao: "a Prefeitura",
		Passos: []string{
			"Responda ao aviso de cookies, se aparecer.",
			"Em Tipo de Certidão, escolha Certidão Tributária Mobiliária.",
			colar,
			"Digite o código da imagem e toque em Emitir. O PDF baixa sozinho.",
		},
		Aviso: aviso + " Se houver pendência, o site não emite na hora: o pedido segue pelo DUC, com a Senha Web do contribuinte.",
	}
}

// Emitir existe só para cumprir a interface: o portal recusa programas.
func (c *Conector) Emitir(context.Context, consultado.Consultado, aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	return certidao.Certidao{}, aplicacao.ErrSoNoPortal
}
