// Package receita é o conector da certidão de débitos federais (tributos da
// Receita Federal e Dívida Ativa da União, da PGFN).
//
// Análise do portal (12/2026): https://servicos.receitafederal.gov.br/servico/certidoes/
// é um app Angular, sem login. Da maior automação para a menor:
//
//   - servidor emite: a API exige o token de um hCaptcha (X-Captcha-Token);
//   - captcha resolvido no Atesta: o hCaptcha só vale no domínio da Receita;
//   - navegador do advogado chama a API: sem CORS (preflight devolve 405);
//   - site aberto já preenchido: o formulário só lê a própria sessão, os
//     parâmetros do link são descartados e #/home/cpf aberto direto fica em
//     branco. O link tem de ser o da página inicial;
//   - copiar e colar: funciona, inclusive na data. É o que usamos.
//
// Conferido no portal, pelo navegador: os rótulos dos passos, a colagem no CPF e
// na data, e que o site barra o Cmd+V do Mac (o menu Colar funciona). No código
// do site: o PDF baixa sozinho e, se já houver certidão válida, uma janela
// oferece "Consultar Certidão" ou "Emitir Nova Certidão".
//
// A emissão real funcionou em produção (12/2026). Não testado: CNPJ de filial,
// CNPJ com letras e contribuinte com pendência.
//
// Fase de comercialização: a API oficial Consulta CND, do SERPRO, emite sem
// captcha nem advogado e devolve o PDF, que iria no e-mail do Atesta. Custa
// R$ 0,8788 por consulta até 5.000 por mês, sem mensalidade (preço de
// 22/12/2026, https://loja.serpro.gov.br/product/consultacnd). Cobra também
// quando a certidão não sai ou ainda está em processamento, e a contratação
// pede e-CNPJ. Ver README, "Receita/PGFN: caminho pago".
package receita

import (
	"context"
	"strings"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

const CodigoConector = "receita-pgfn"

// Conector implementa aplicacao.ConectorPorLink.
type Conector struct{ urlBase string }

// Novo cria o conector.
func Novo(urlBase string) *Conector { return &Conector{urlBase: strings.TrimRight(urlBase, "/")} }

func (c *Conector) Codigo() string { return CodigoConector }
func (c *Conector) Nome() string {
	return "Certidão de débitos federais (Receita Federal e PGFN)"
}
func (c *Conector) NomeCurto() string              { return "Débitos federais · Receita/PGFN" }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *Conector) Observacao() string {
	return "você emite no site da Receita, e o PDF baixa no seu aparelho: ele não vai no e-mail do Atesta. Para CPF, a Receita pede também a data de nascimento."
}

// Roteiro não leva o documento na URL: o site o ignora, e ela ficaria no
// histórico do navegador.
func (c *Conector) Roteiro(cons consultado.Consultado) aplicacao.RoteiroPortal {
	pessoaFisica := cons.Documento.EhPessoaFisica()
	passos := []string{"Toque em Pessoa Jurídica.", "Cole o CNPJ."}
	var lidos []aplicacao.DadoLido
	if pessoaFisica {
		lidos = []aplicacao.DadoLido{aplicacao.LidoNascimento}
		passos = []string{"Toque em Pessoa Física.", "Cole o CPF e informe a data de nascimento."}
	}
	return aplicacao.RoteiroPortal{
		URL: c.urlBase + "/servico/certidoes/", Orgao: "a Receita",
		Passos: append(passos,
			"Toque em Emitir Certidão e, se aparecer uma verificação, responda. O PDF baixa sozinho.",
			"Se o site avisar que já existe uma certidão válida, escolha Consultar Certidão para baixar a atual ou Emitir Nova Certidão.",
		),
		Aviso: "No Mac, o site não aceita Cmd+V: cole pelo menu Editar > Colar ou com o botão direito do mouse.",
		Lidos: lidos,
	}
}

// Emitir existe só para cumprir a interface: o portal exige captcha próprio.
func (c *Conector) Emitir(context.Context, consultado.Consultado, aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	return certidao.Certidao{}, aplicacao.ErrSoNoPortal
}
