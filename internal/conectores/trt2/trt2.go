// Package trt2 é o conector da Certidão Eletrônica de Ações Trabalhistas do
// TRT da 2ª Região (Grande São Paulo e Baixada Santista), processos
// eletrônicos (PJe).
//
// Análise do portal (12/2026): https://pje.trt2.jus.br/certidoes é uma página
// Angular sobre uma API JSON sem login, em /pje-certidoes-api/api:
//
//	GET  /propriedades → {"tipoDeCaptcha": "INTERNO", ...}
//	POST /captcha      {pesquisa, igual à da emissão} → {"token", "imagem": "<jpeg base64>"}
//	     com o cabeçalho "auditivo: true", traz também "audio" (wav base64)
//	POST /captcha/solucao, cabeçalhos PJe-Captcha-Token-Desafio e
//	     PJe-Captcha-Resposta-Desafio → 2xx com PJe-Captcha-Token-Acesso
//	POST /certidoes/trabalhistas/emissao, cabeçalho PJe-Captcha-Token-Acesso
//	     {"criterioDeEmissao": "RAIZ_DE_CNPJ"|"CPF", "nome", "numeroDoDocumento",
//	      "respostaDoReCaptcha"} → {"codigo": 209797793918}
//	GET  /certidoes/trabalhistas/{codigo} → {"conteudoHTML"} (sem captcha)
//	     404 {"codigoErro": "CER-007", "mensagem": "Certidão 1 inexistente ou expirada"}
//
// Captcha errado ou vencido: 498 com corpo {}. São 6 caracteres [a-z0-9] e a
// página considera a imagem vencida em 60 s.
//
// Gravado do portal: captcha, 498, 404, uma certidão de CNPJ com processos e
// uma de CPF sem processos. O fluxo completo foi conferido com uma emissão real.
// Nunca vimos um 400/422: a leitura da mensagem segue o formato do 404.
//
// A certidão é HTML, não PDF: o conector confere o documento pesquisado e
// gera um PDF com o texto integral. A pesquisa de CNPJ é pela raiz (matriz e
// filiais) e só aceita números.
//
// Processos físicos ficam de fora: são outro sistema, cujo endereço oficial
// bloqueia acesso por programa.
package trt2

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
	"github.com/gatolegal/atesta/internal/dominio/documento"
)

const (
	CodigoConector = "trt2-pje"

	caminhoAPI = "/pje-certidoes-api/api"

	cabecalhoDesafio  = "PJe-Captcha-Token-Desafio"
	cabecalhoResposta = "PJe-Captcha-Resposta-Desafio"
	cabecalhoAcesso   = "PJe-Captcha-Token-Acesso"

	statusCaptchaInvalido = 498 // não padronizado; usado pelo PJe

	limiteCaptcha   = 4 << 20 // o áudio em base64 tem ~400 KB
	limiteCertidao  = 8 << 20 // 2.852 processos ocupam 124 KB
	limiteErro      = 16 << 10
	limiteToken     = 512
	tamanhoCaptcha  = 6
	validadeCaptcha = 60 * time.Second
	// A Lambda web tem 30 s para a requisição inteira, e a emissão faz 3 chamadas.
	prazoEmissao = 25 * time.Second
)

// Conector implementa aplicacao.ConectorComDesafio.
type Conector struct {
	cliente *http.Client
	urlBase string
	agora   func() time.Time
}

// Novo cria o conector. O cliente HTTP deve ter timeout configurado.
func Novo(cliente *http.Client, urlBase string, agora func() time.Time) *Conector {
	return &Conector{cliente: cliente, urlBase: strings.TrimRight(urlBase, "/"), agora: agora}
}

func (c *Conector) Codigo() string { return CodigoConector }
func (c *Conector) Nome() string {
	return "Certidão de Ações Trabalhistas, processos eletrônicos (TRT2)"
}
func (c *Conector) NomeCurto() string              { return "Ações trabalhistas · TRT2" }
func (c *Conector) Desafio() aplicacao.TipoDesafio { return aplicacao.DesafioCaptcha }
func (c *Conector) Observacao() string {
	return "cobre só a Grande São Paulo e a Baixada Santista; não inclui processos físicos nem arquivados definitivamente."
}

// Aceita recusa o CNPJ alfanumérico, que o formulário do portal não lê.
func (c *Conector) Aceita(cons consultado.Consultado) error {
	if cons.Documento.Tipo() == documento.CNPJ && strings.ContainsFunc(cons.Documento.Numero()[:8], func(r rune) bool { return r > '9' }) {
		return fmt.Errorf("%w: o TRT2 ainda não aceita CNPJ com letras", aplicacao.ErrDadosRecusados)
	}
	return nil
}

// NovoDesafio busca um captcha no portal, já com o áudio (acessibilidade).
// A pesquisa vai junto, como na página.
func (c *Conector) NovoDesafio(ctx context.Context, cons consultado.Consultado) (aplicacao.Desafio, error) {
	resp, err := c.chamar(ctx, http.MethodPost, "/captcha", novaPesquisa(cons.Documento), map[string]string{"auditivo": "true"})
	if err != nil {
		return aplicacao.Desafio{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return aplicacao.Desafio{}, fmt.Errorf("%w: captcha respondeu HTTP %d", aplicacao.ErrPortalIndisponivel, resp.StatusCode)
	}
	var r struct{ Token, Imagem, Audio string }
	if err := json.NewDecoder(io.LimitReader(resp.Body, limiteCaptcha)).Decode(&r); err != nil {
		return aplicacao.Desafio{}, fmt.Errorf("%w: captcha ilegível: %v", aplicacao.ErrPortalIndisponivel, err)
	}
	imagem, errImg := base64.StdEncoding.DecodeString(r.Imagem)
	audio, errAudio := base64.StdEncoding.DecodeString(r.Audio)
	if !tokenValido(r.Token) || errImg != nil || len(imagem) == 0 || errAudio != nil {
		return aplicacao.Desafio{}, fmt.Errorf("%w: captcha em formato inesperado", aplicacao.ErrPortalIndisponivel)
	}
	d := aplicacao.Desafio{
		Token: r.Token, Imagem: imagem, TipoImagem: "image/jpeg", ExpiraEm: c.agora().Add(validadeCaptcha),
		CodigoPorta: CodigoConector, Caracteres: tamanhoCaptcha,
	}
	if len(audio) > 0 {
		d.Audio, d.TipoAudio = audio, "audio/wav"
	}
	return d, nil
}

type pesquisa struct {
	Criterio  string `json:"criterioDeEmissao"`
	Nome      string `json:"nome"`
	Documento string `json:"numeroDoDocumento"`
	ReCaptcha string `json:"respostaDoReCaptcha"`
}

func novaPesquisa(d documento.Documento) pesquisa {
	if d.EhPessoaFisica() {
		return pesquisa{Criterio: "CPF", Documento: d.Formatado()}
	}
	return pesquisa{Criterio: "RAIZ_DE_CNPJ", Documento: d.Formatado()[:10]}
}

// Emitir resolve o captcha com a resposta do advogado, emite e gera o PDF.
func (c *Conector) Emitir(ctx context.Context, cons consultado.Consultado, r aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	// Solicitar já filtra; aqui garante que nenhum outro caminho mande ao portal
	// um CNPJ que ele leria errado.
	if err := c.Aceita(cons); err != nil {
		return certidao.Certidao{}, err
	}
	resposta := strings.ToLower(strings.TrimSpace(r.Resposta))
	if !tokenValido(r.Token) || len(resposta) != tamanhoCaptcha || !alfanumerico(resposta) {
		return certidao.Certidao{}, fmt.Errorf("%w: captcha não informado", aplicacao.ErrDesafioInvalido)
	}
	ctx, cancelar := context.WithTimeout(ctx, prazoEmissao)
	defer cancelar()

	p := novaPesquisa(cons.Documento)
	desafio := map[string]string{cabecalhoDesafio: r.Token, cabecalhoResposta: resposta}
	acesso, err := c.resolver(ctx, p, desafio)
	if err != nil {
		return certidao.Certidao{}, err
	}
	codigo, err := c.emitir(ctx, p, acesso)
	if err != nil {
		return certidao.Certidao{}, err
	}
	// A certidão já existe no portal: uma segunda tentativa evita que uma
	// oscilação custe outro captcha ao advogado.
	html, err := c.baixar(ctx, codigo)
	if errors.Is(err, aplicacao.ErrPortalIndisponivel) {
		html, err = c.baixar(ctx, codigo)
	}
	if err != nil {
		return certidao.Certidao{}, err
	}
	conteudo, err := gerarPDF(html, codigo, p.Documento, c.urlBase+"/certidoes/", c.agora())
	if err != nil {
		return certidao.Certidao{}, fmt.Errorf("%w: %v", aplicacao.ErrPortalIndisponivel, err)
	}
	return certidao.Certidao{
		Conector:    CodigoConector,
		NomeArquivo: "trt2-" + cons.Documento.Numero() + ".pdf",
		Conteudo:    conteudo,
		EmitidaEm:   c.agora(),
	}, nil
}

// resolver troca a resposta do captcha pelo cabeçalho que autoriza a emissão.
func (c *Conector) resolver(ctx context.Context, p pesquisa, desafio map[string]string) (map[string]string, error) {
	resp, err := c.chamar(ctx, http.MethodPost, "/captcha/solucao", p, desafio)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := erroDoPortal(resp, "solução do captcha"); err != nil {
		return nil, err
	}
	if token := resp.Header.Get(cabecalhoAcesso); token != "" {
		return map[string]string{cabecalhoAcesso: token}, nil
	}
	return desafio, nil // a página faz o mesmo quando não vem token de acesso
}

func (c *Conector) emitir(ctx context.Context, p pesquisa, acesso map[string]string) (string, error) {
	resp, err := c.chamar(ctx, http.MethodPost, "/certidoes/trabalhistas/emissao", p, acesso)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if err := erroDoPortal(resp, "emissão"); err != nil {
		return "", err
	}
	var r struct {
		Codigo int64 `json:"codigo"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, limiteErro)).Decode(&r); err != nil || r.Codigo <= 0 {
		return "", fmt.Errorf("%w: emissão sem código de verificação", aplicacao.ErrPortalIndisponivel)
	}
	return strconv.FormatInt(r.Codigo, 10), nil
}

func (c *Conector) baixar(ctx context.Context, codigo string) (string, error) {
	resp, err := c.chamar(ctx, http.MethodGet, "/certidoes/trabalhistas/"+codigo, nil, nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: certidão %s respondeu HTTP %d", aplicacao.ErrPortalIndisponivel, codigo, resp.StatusCode)
	}
	var r struct {
		ConteudoHTML string `json:"conteudoHTML"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, limiteCertidao)).Decode(&r); err != nil || r.ConteudoHTML == "" {
		return "", fmt.Errorf("%w: certidão %s ilegível", aplicacao.ErrPortalIndisponivel, codigo)
	}
	return r.ConteudoHTML, nil
}

func (c *Conector) chamar(ctx context.Context, metodo, caminho string, corpo any, cabecalhos map[string]string) (*http.Response, error) {
	var leitor io.Reader
	if corpo != nil {
		b, err := json.Marshal(corpo)
		if err != nil {
			return nil, err
		}
		leitor = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, c.urlBase+caminhoAPI+caminho, leitor)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if corpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for nome, valor := range cabecalhos {
		req.Header.Set(nome, valor)
	}
	resp, err := c.cliente.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", aplicacao.ErrPortalIndisponivel, err)
	}
	return resp, nil
}

// erroDoPortal classifica a resposta. A etapa só entra nos erros que ficam no
// log; a recusa de dados vai para o e-mail do advogado.
func erroDoPortal(resp *http.Response, etapa string) error {
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == statusCaptchaInvalido:
		return fmt.Errorf("%w: %s", aplicacao.ErrDesafioInvalido, etapa)
	case resp.StatusCode == http.StatusBadRequest, resp.StatusCode == http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: %s", aplicacao.ErrDadosRecusados, mensagemDeErro(resp.Body))
	default: // inclui 403: o portal pode passar a bloquear o IP da AWS
		return fmt.Errorf("%w: %s respondeu HTTP %d", aplicacao.ErrPortalIndisponivel, etapa, resp.StatusCode)
	}
}

// mensagemDeErro devolve o texto do portal, limpo e curto (vai para o e-mail).
func mensagemDeErro(corpo io.Reader) string {
	var e struct {
		Mensagem string `json:"mensagem"`
	}
	if err := json.NewDecoder(io.LimitReader(corpo, limiteErro)).Decode(&e); err != nil || e.Mensagem == "" {
		return "o portal não informou o motivo"
	}
	msg := []rune(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, e.Mensagem))
	if len(msg) > 200 {
		return string(msg[:200]) + "…"
	}
	return string(msg)
}

// tokenValido barra quebra de linha e afins: o token volta do navegador e vai
// em um cabeçalho HTTP.
func tokenValido(s string) bool { return s != "" && len(s) <= limiteToken && alfanumerico(s) }

func alfanumerico(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool {
		return (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	})
}

var (
	_ aplicacao.ConectorComDesafio    = (*Conector)(nil)
	_ aplicacao.ConectorSeletivo      = (*Conector)(nil)
	_ aplicacao.ConectorComObservacao = (*Conector)(nil)
	_ aplicacao.ConectorComNomeCurto  = (*Conector)(nil)
)
