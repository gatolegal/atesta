// Package fgts é o conector do Certificado de Regularidade do FGTS (CRF),
// emitido pela Caixa para empregadores.
//
// Análise do portal (12/2026): https://consulta-crf.caixa.gov.br é um app
// Angular, sem login e sem captcha próprio, sobre a API
// https://consulta-crf.caixa.gov.br/api/empregador:
//
//	POST /consultar    {tipoInscricao: cnpj|cpf, inscricao, uf}
//	GET  /emitir-crf   ?codigoPessoa=
//
// Da maior automação para a menor:
//
//   - servidor emite: a API manda programas para a verificação antirrobô da
//     Radware, e não contornamos isso;
//   - navegador do advogado chama a API: o preflight de outra origem é recusado
//     (403, sem CORS);
//   - site aberto já preenchido: o formulário não lê o link nem a sessão;
//   - copiar e colar: funciona. É o que usamos.
//
// Conferido no portal, pelo navegador: rótulos do formulário, CNPJ já escolhido
// e colagem no campo. No código do site: o resultado some em 2 minutos, e o
// certificado não tem download, só a janela de impressão. Nas dúvidas
// frequentes: validade de 30 dias, renovação a partir do 26º, e um certificado
// para cada estabelecimento.
//
// A emissão real com CNPJ de matriz funcionou em produção (12/2026). Não
// testado: CPF, CNPJ de filial, CNPJ com letras e empregador irregular.
package fgts

import (
	"context"
	"strings"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

const CodigoConector = "fgts-crf"

// Conector implementa aplicacao.ConectorPorLink.
type Conector struct{ urlBase string }

// Novo cria o conector.
func Novo(urlBase string) *Conector { return &Conector{urlBase: strings.TrimRight(urlBase, "/")} }

func (c *Conector) Codigo() string                 { return CodigoConector }
func (c *Conector) Nome() string                   { return "Certificado de Regularidade do FGTS (Caixa)" }
func (c *Conector) NomeCurto() string              { return "FGTS · Caixa" }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *Conector) Observacao() string {
	return "só existe para empregador cadastrado no FGTS, empresa ou pessoa física. Você emite no site da Caixa e salva o PDF: ele não vai no e-mail do Atesta."
}

// Roteiro não leva o documento na URL: o site o ignora, e ela ficaria no
// histórico do navegador.
func (c *Conector) Roteiro(cons consultado.Consultado) aplicacao.RoteiroPortal {
	colar := "Em Inscrição, cole o CNPJ e toque em Consultar."
	aviso := "Matriz e filial têm certificados separados."
	if cons.Documento.EhPessoaFisica() {
		// A troca vem antes: o campo começa com o formato do CNPJ.
		colar = "Em Tipo de Inscrição, troque CNPJ por CPF. Depois, cole o CPF em Inscrição e toque em Consultar."
		aviso = "Se a Caixa não encontrar o CPF, a pessoa pode não ser empregadora. Isso não vale como certidão de regularidade."
	}
	return aplicacao.RoteiroPortal{
		URL: c.urlBase + "/", Orgao: "a Caixa",
		Passos: []string{
			colar,
			"No resultado, toque em Certificado de Regularidade do FGTS - CRF. O link só aparece se o empregador estiver regular.",
			"Toque em Visualizar e, na janela de impressão, escolha Salvar como PDF. O site não oferece download.",
		},
		Aviso: aviso + " O resultado some da tela em 2 minutos; se acontecer, consulte de novo.",
	}
}

// Emitir existe só para cumprir a interface: o portal recusa programas.
func (c *Conector) Emitir(context.Context, consultado.Consultado, aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	return certidao.Certidao{}, aplicacao.ErrSoNoPortal
}
