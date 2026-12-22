// Package cjf é o conector da Certidão Unificada da Justiça Federal, usada
// aqui só para a 3ª Região (TRF3 e Justiça Federal em SP e MS).
//
// Análise do portal (12/2026): https://certidao-unificada.cjf.jus.br é um app
// Angular, sem login e com o reCAPTCHA desligado, sobre a API
// https://certidao-unificada-backend.cjf.jus.br/api:
//
//	GET  /orgaos          aberto: tribunais, situação e tempo médio de resposta
//	POST /certidoes       {nomeSocial, cpfCnpj, tipo: CRIM|CIV|ELE, orgaos, emailSolicitante}
//	GET  /certidoes/{id}/sse/pdf   o PDF em base64, se ficar pronto na hora
//
// O firewall recusa /certidoes (HTTP 200, "Solicitação Rejeitada") quando a
// chamada vem de programa ou de página de outro site, e não contornamos isso.
// A tela também não lê dados do link. Por isso quem emite é o advogado, no
// site do CJF, colando o documento.
//
// Conferido no portal, pelo navegador:
//   - só com o TRF-3 marcado, a certidão cível consulta os sistemas do 1º e do
//     2º grau e o PJe, e sai com o nome do cadastro da Receita; o PDF baixa
//     sozinho e também chega por e-mail;
//   - com um pedido em andamento, o mesmo documento é recusado, qualquer que
//     seja o tipo ou o tribunal; outro documento passa;
//   - a criminal, pedida depois que a cível chegou, sai normalmente;
//   - o prazo máximo de resposta é de 6 horas (GET /certidoes/prazo-envio-resposta);
//   - o TRF2 levava cerca de 3 minutos em média, contra 6 segundos do TRF3.
//
// Não testado: CNPJ, CNPJ com letras e certidão com apontamento (o CJF informa
// que ela chega só por e-mail).
package cjf

import (
	"context"
	"strings"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

const CodigoConector = "cjf-trf3"

// Conector implementa aplicacao.ConectorPorLink.
type Conector struct{ urlBase string }

// Novo cria o conector.
func Novo(urlBase string) *Conector { return &Conector{urlBase: strings.TrimRight(urlBase, "/")} }

func (c *Conector) Codigo() string { return CodigoConector }
func (c *Conector) Nome() string {
	return "Certidão da Justiça Federal da 3ª Região (TRF3, SP e MS)"
}
func (c *Conector) NomeCurto() string              { return "Justiça Federal · TRF3" }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *Conector) Observacao() string {
	return "cobre o 1º e o 2º grau só em SP e MS. Você pede no site do CJF, e o PDF baixa no seu aparelho e chega em um e-mail do CJF: ele não vai no e-mail do Atesta."
}

// Roteiro não leva o documento na URL: ela ficaria no histórico do navegador.
func (c *Conector) Roteiro(cons consultado.Consultado) aplicacao.RoteiroPortal {
	colar := "Cole o CPF e informe o seu e-mail nos dois campos."
	if !cons.Documento.EhPessoaFisica() {
		colar = "Marque CNPJ, cole o número e informe o seu e-mail nos dois campos."
	}
	return aplicacao.RoteiroPortal{
		URL: c.urlBase + "/#/solicitacao-certidao", Orgao: "o CJF",
		Passos: []string{
			"Em Tipo de certidão, escolha Cível.",
			"Em Órgãos, toque na caixa do topo para desmarcar todos e marque só o Tribunal Regional Federal da 3ª Região. Os outros podem atrasar a certidão em horas.",
			colar,
			"Toque em Solicitar certidão. O PDF baixa sozinho e também chega ao seu e-mail; se não baixar, aguarde o e-mail do CJF.",
			"Para a criminal, só depois que a cível chegar: troque o tipo e solicite de novo.",
		},
		PedeEmail: true,
		Aviso:     "Se aparecer “Já existe uma solicitação em andamento”, espere a certidão anterior chegar ao seu e-mail, o que pode levar até 6 horas. O CJF aceita um pedido por vez para cada CPF ou CNPJ.",
	}
}

// Emitir existe só para cumprir a interface: o portal recusa programas.
func (c *Conector) Emitir(context.Context, consultado.Consultado, aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	return certidao.Certidao{}, aplicacao.ErrSoNoPortal
}
