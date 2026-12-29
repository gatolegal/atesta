// Package tjsp tem os conectores das certidões de distribuição de 1º grau do
// Tribunal de Justiça de São Paulo: cível e criminal do SAJ, e a do eproc, que o
// próprio tribunal exige como complemento das duas.
//
// Análise dos portais (12/2026):
//
// SAJ, https://esaj.tjsp.jus.br/sco/abrirCadastro.do: sem login, com token CSRF,
// reCAPTCHA v3 invisível e cookies SameSite=Strict. O pedido vai por POST para
// /sco/salvarCadastro.do; o tribunal devolve um protocolo por e-mail, e a
// certidão é baixada em /sco/abrirDownload.do. Modelos: 52 cível em geral, 6
// criminal, 58 falências, 54 inventários.
//
// eproc, https://certidoes.tjsp.jus.br: exige gov.br prata ou ouro.
//
// Da maior automação para a menor, no SAJ:
//
//   - servidor emite: exige o reCAPTCHA, e não contornamos isso;
//   - navegador do advogado chama o portal: cookies SameSite=Strict e CSRF;
//   - site aberto já preenchido: em parte. O link aceita entity.cdModelo e
//     entity.tpPessoa. O servidor também lê nome, CPF e e-mail, mas o JavaScript
//     da página apaga os campos de texto ao carregar (e o CPF ficaria na URL).
//     Por POST de outro site, a resposta é 400;
//   - copiar e colar o resto. É o que usamos.
//
// Conferido no portal, pelo navegador: modelo e tipo de pessoa pelo link, campos
// de cada modelo e colagem (simulada) de nome, CPF, CNPJ, nascimento e e-mail.
//
// Pedido cível real de pessoa física enviado em produção (12/2026): o e-mail traz
// o número, um link para baixar e o prazo máximo de 5 dias, sem a certidão. Os
// campos do criminal também foram conferidos.
//
// Não testado: a certidão pronta, empresa, as telas do eproc depois do login e
// CNPJ com letras.
package tjsp

import (
	"context"
	"net/url"
	"strings"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

const (
	CodigoCivel    = "tjsp-civel"
	CodigoCriminal = "tjsp-criminal"
	CodigoEproc    = "tjsp-eproc"
)

// Conector implementa aplicacao.ConectorPorLink para uma das certidões.
type Conector struct {
	codigo, nome, nomeCurto, observacao string
	roteiro                             func(consultado.Consultado) aplicacao.RoteiroPortal
}

func (c *Conector) Codigo() string                 { return c.codigo }
func (c *Conector) Nome() string                   { return c.nome }
func (c *Conector) NomeCurto() string              { return c.nomeCurto }
func (c *Conector) Observacao() string             { return c.observacao }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *Conector) Roteiro(cons consultado.Consultado) aplicacao.RoteiroPortal {
	return c.roteiro(cons)
}

// NovoCivel cria o conector da certidão cível do SAJ.
func NovoCivel(urlSAJ string) *Conector {
	return &Conector{
		codigo: CodigoCivel, nome: "Certidão de distribuição cível de 1º grau (TJSP, sistema SAJ)", nomeCurto: "Cível SAJ · TJSP",
		observacao: "só cobre processos do sistema SAJ; o tribunal exige também a do eproc. Você pede no site do TJSP e baixa o PDF lá: ele não vai no e-mail do Atesta.",
		roteiro:    func(cons consultado.Consultado) aplicacao.RoteiroPortal { return roteiroSAJ(urlSAJ, "52", false, cons) },
	}
}

// NovoCriminal cria o conector da certidão criminal do SAJ.
func NovoCriminal(urlSAJ string) *Conector {
	return &Conector{
		codigo: CodigoCriminal, nome: "Certidão de ações e execuções criminais de 1º grau (TJSP, sistema SAJ)", nomeCurto: "Criminal SAJ · TJSP",
		observacao: "só cobre processos do sistema SAJ; o tribunal exige também a do eproc. Para pessoa física, pede RG, nome da mãe e nascimento. O PDF não vai no e-mail do Atesta.",
		roteiro:    func(cons consultado.Consultado) aplicacao.RoteiroPortal { return roteiroSAJ(urlSAJ, "6", true, cons) },
	}
}

// roteiroSAJ leva no link só o modelo e o tipo de pessoa: nada do consultado.
func roteiroSAJ(urlBase, modelo string, criminal bool, cons consultado.Consultado) aplicacao.RoteiroPortal {
	pessoa, preencher := "J", "Preencha a razão social completa e cole o CNPJ."
	lidos := []aplicacao.DadoLido{aplicacao.LidoNome}
	if cons.Documento.EhPessoaFisica() {
		pessoa, preencher = "F", "Preencha o nome completo, cole o CPF e informe o RG, conferindo com o documento. Quem só tem a nova identidade (CIN) usa, no lugar do RG: DECLARA NÃO POSSUIR RG."
		lidos = append(lidos, aplicacao.LidoRG)
		if criminal {
			lidos = append(lidos, aplicacao.LidoMae, aplicacao.LidoNascimento)
			preencher += " Informe também gênero, nome da mãe e nascimento."
		}
	}
	return aplicacao.RoteiroPortal{
		URL:   strings.TrimRight(urlBase, "/") + "/sco/abrirCadastro.do?" + url.Values{"entity.cdModelo": {modelo}, "entity.tpPessoa": {pessoa}}.Encode(),
		Orgao: "o TJSP",
		Passos: []string{
			"O modelo da certidão e o tipo de pessoa já vêm escolhidos.",
			preencher,
			"Em E-Mail, cole o seu. Marque a confirmação e toque em Enviar.",
			"O TJSP manda um e-mail com um link, sem anexo. A certidão fica pronta em até 5 dias: abra o link para baixar.",
		},
		Aviso: "Sozinha, esta certidão é incompleta: o TJSP exige também a do eproc.",
		Lidos: lidos, PedeEmail: true,
	}
}

// NovoEproc cria o conector da certidão do eproc, que complementa as do SAJ.
func NovoEproc(urlBase string) *Conector {
	return &Conector{
		codigo: CodigoEproc, nome: "Certidões de distribuição de 1º grau (TJSP, sistema eproc)", nomeCurto: "Cível e criminal eproc · TJSP",
		observacao: "complementa as do SAJ. Exige a sua conta gov.br, nível prata ou ouro. O PDF não vai no e-mail do Atesta.",
		roteiro: func(consultado.Consultado) aplicacao.RoteiroPortal {
			return aplicacao.RoteiroPortal{
				URL: strings.TrimRight(urlBase, "/") + "/", Orgao: "o TJSP",
				Passos: []string{
					"Toque em Entrar com gov.br e use a sua conta, nível prata ou ouro.",
					"Para a cível, escolha Comarcas e Turmas Recursais (Primeiro Grau) - Cível.",
					"Para a criminal, escolha Criminal e Execuções Criminais - Comarcas e Turmas Recursais (Primeiro Grau).",
					"Preencha os dados de quem você está consultando, não os seus, e envie.",
				},
				Aviso: "São dois pedidos: um para a cível e outro para a criminal.",
				Lidos: []aplicacao.DadoLido{aplicacao.LidoNome, aplicacao.LidoRG, aplicacao.LidoMae, aplicacao.LidoNascimento}, PedeEmail: true,
			}
		},
	}
}

// Emitir existe só para cumprir a interface: o SAJ exige reCAPTCHA, e o eproc, gov.br.
func (c *Conector) Emitir(context.Context, consultado.Consultado, aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	return certidao.Certidao{}, aplicacao.ErrSoNoPortal
}
