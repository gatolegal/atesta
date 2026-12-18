// Package trt2fisico é o conector da Certidão de Ações Trabalhistas do TRT da
// 2ª Região para processos físicos (em papel), sistema separado do PJe.
//
// Análise do portal (12/2026): o endereço oficial, em
// https://aplicacoes10.trt2.jus.br/certidao_trabalhista_eletronica/public/index.php,
// responde 403 a programas, e não contornamos isso. No navegador funciona, sem
// login e sem captcha à vista. Por isso quem emite é o advogado, no site do
// tribunal, com os dados já preenchidos:
//
//	POST /index/solicitacao, aceito quando enviado de outro site
//	     tipoDocumentoPesquisado    1 = CPF, 2 = CNPJ
//	     numeroDocumentoPesquisado  formatado
//	     nomePesquisado             obrigatório
//	     jurisdicao                 0 = todas
//	     periodo                    1 = global (data_inicial e data_final vazias)
//	→ /index/imprimecertidao, com o botão "Visualizar Certidão"
//	→ /index/recuperarcertidao, que baixa certidao.pdf (PDF oficial, com número
//	  e código de autenticidade)
//
// Preencher pela query string não funciona. A pesquisa usa o documento (no
// CNPJ, a raiz) e, nos processos sem CPF/CNPJ cadastrado, o nome idêntico: um
// nome diferente pode esconder processos.
//
// O clique em "Visualizar Certidão" fica com o advogado: o Atesta não sabe
// quando o tribunal terminou, e abrir recuperarcertidao antes da hora poderia
// baixar a certidão anterior da mesma sessão, de outra pessoa.
//
// Conferido com um CNPJ com processos. Não testado: CPF, certidão negativa,
// nome com acento e CNPJ com letras.
package trt2fisico

import (
	"context"
	"strings"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

const (
	CodigoConector = "trt2-fisico"

	caminhoSolicitacao = "/certidao_trabalhista_eletronica/public/index.php/index/solicitacao"
)

// Conector implementa aplicacao.ConectorNoPortal.
type Conector struct{ urlBase string }

// Novo cria o conector.
func Novo(urlBase string) *Conector { return &Conector{urlBase: strings.TrimRight(urlBase, "/")} }

func (c *Conector) Codigo() string { return CodigoConector }
func (c *Conector) Nome() string {
	return "Certidão de Ações Trabalhistas, processos físicos (TRT2)"
}
func (c *Conector) NomeCurto() string              { return "Processos físicos · TRT2" }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *Conector) Observacao() string {
	return "cobre só os processos em papel. O site do TRT2 pede o nome completo, e o PDF baixa no seu aparelho: ele não vai no e-mail."
}

func (c *Conector) Endereco() string { return c.urlBase }

// Formulario pede sempre a pesquisa mais ampla: todas as jurisdições e todo o período.
func (c *Conector) Formulario(cons consultado.Consultado) aplicacao.FormularioPortal {
	tipo := "2"
	if cons.Documento.EhPessoaFisica() {
		tipo = "1"
	}
	return aplicacao.FormularioPortal{
		URL: c.urlBase + caminhoSolicitacao, Orgao: "TRT2", CampoNome: "nomePesquisado",
		Campos: []aplicacao.CampoPortal{
			{Nome: "tipoDocumentoPesquisado", Valor: tipo},
			{Nome: "numeroDocumentoPesquisado", Valor: cons.Documento.Formatado()},
			{Nome: "jurisdicao", Valor: "0"},
			{Nome: "periodo", Valor: "1"},
			{Nome: "data_inicial"}, {Nome: "data_final"},
		},
	}
}

// Emitir existe só para cumprir a interface: o portal recusa programas.
func (c *Conector) Emitir(context.Context, consultado.Consultado, aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	return certidao.Certidao{}, aplicacao.ErrSoNoPortal
}
