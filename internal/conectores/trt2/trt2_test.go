package trt2_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/conectores/trt2"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

// testdata/ tem respostas reais do portal gravadas em 12/2026: o áudio foi
// truncado e a certidão ficou só com os 4 primeiros grupos de processos. A
// consulta é de uma empresa, com dados públicos. Na certidão de CPF, o CPF e o
// código de verificação foram trocados (o código abriria a certidão original).

const (
	cnpjCertidao = "33.000.167/0001-01"
	codigoReal   = "209797793918"
	api          = "/pje-certidoes-api/api"
)

var agora = time.Date(2026, 12, 18, 13, 19, 0, 0, time.UTC)

// portal simula a API. Os campos trocam a resposta de cada etapa.
type portal struct {
	solucao, emissao int // status; 0 = sucesso
	corpoErro        string
	semTokenAcesso   bool
	falhasCertidao   int // quantas vezes a consulta da certidão falha antes de responder
	html             func(string) string
	certidao         string // arquivo em testdata/; vazio = certidao.json

	corpos     []map[string]string
	cabecalhos []http.Header
	consultas  int
}

func fixture(t *testing.T, nome string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + nome)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (p *portal) conector(t *testing.T) *trt2.Conector {
	t.Helper()
	registrar := func(r *http.Request) {
		var corpo map[string]string
		_ = json.NewDecoder(r.Body).Decode(&corpo)
		p.corpos, p.cabecalhos = append(p.corpos, corpo), append(p.cabecalhos, r.Header)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+api+"/captcha", func(w http.ResponseWriter, r *http.Request) {
		registrar(r)
		_, _ = w.Write(fixture(t, "captcha.json"))
	})
	mux.HandleFunc("POST "+api+"/captcha/solucao", func(w http.ResponseWriter, r *http.Request) {
		registrar(r)
		if p.solucao != 0 {
			w.WriteHeader(p.solucao)
			_, _ = w.Write([]byte(p.corpoErro))
			return
		}
		if !p.semTokenAcesso {
			w.Header().Set("PJe-Captcha-Token-Acesso", "acesso123")
		}
	})
	mux.HandleFunc("POST "+api+"/certidoes/trabalhistas/emissao", func(w http.ResponseWriter, r *http.Request) {
		registrar(r)
		if p.emissao != 0 {
			w.WriteHeader(p.emissao)
			_, _ = w.Write([]byte(p.corpoErro))
			return
		}
		_, _ = w.Write([]byte(`{"codigo":` + codigoReal + `}`))
	})
	mux.HandleFunc("GET "+api+"/certidoes/trabalhistas/"+codigoReal, func(w http.ResponseWriter, _ *http.Request) {
		p.consultas++
		if p.consultas <= p.falhasCertidao {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var c map[string]string
		if err := json.Unmarshal(fixture(t, cmp.Or(p.certidao, "certidao.json")), &c); err != nil {
			t.Error(err)
		}
		if p.html != nil {
			c["conteudoHTML"] = p.html(c["conteudoHTML"])
		}
		_ = json.NewEncoder(w).Encode(c)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return trt2.Novo(srv.Client(), srv.URL, func() time.Time { return agora })
}

func consultar(t *testing.T, doc string) consultado.Consultado {
	t.Helper()
	c, err := consultado.Novo(doc)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var resposta = aplicacao.RespostaDesafio{Token: "abc123", Resposta: " Rb8B7v "}

func TestNovoDesafio_LeCaptchaRealComAudio(t *testing.T) {
	p := &portal{}
	d, err := p.conector(t).NovoDesafio(context.Background(), consultar(t, cnpjCertidao))
	if err != nil {
		t.Fatal(err)
	}
	if d.Token == "" || !bytes.HasPrefix(d.Imagem, []byte("\xff\xd8")) || !bytes.HasPrefix(d.Audio, []byte("RIFF")) || d.Caracteres != 6 {
		t.Errorf("desafio incompleto: token=%q imagem=%d áudio=%d caracteres=%d", d.Token, len(d.Imagem), len(d.Audio), d.Caracteres)
	}
	// Risco: o portal amarra o captcha à pesquisa; sem ela, recusa a resposta certa.
	if corpo := p.corpos[0]; corpo["criterioDeEmissao"] != "RAIZ_DE_CNPJ" || corpo["numeroDoDocumento"] != "33.000.167" {
		t.Errorf("captcha pedido sem a pesquisa: %v", corpo)
	}
	if !d.ExpiraEm.Equal(agora.Add(time.Minute)) || p.cabecalhos[0].Get("auditivo") != "true" {
		t.Errorf("validade = %v, cabeçalho auditivo = %q", d.ExpiraEm, p.cabecalhos[0].Get("auditivo"))
	}
}

func TestEmitir_FluxoDaPagina(t *testing.T) {
	p := &portal{}
	c, err := p.conector(t).Emitir(context.Background(), consultar(t, cnpjCertidao), resposta)
	if err != nil {
		t.Fatal(err)
	}
	if c.Conector != trt2.CodigoConector || !bytes.HasPrefix(c.Conteudo, []byte("%PDF-")) {
		t.Errorf("certidão = %q, %.10q", c.Conector, c.Conteudo)
	}
	if h := p.cabecalhos[0]; h.Get("PJe-Captcha-Token-Desafio") != "abc123" || h.Get("PJe-Captcha-Resposta-Desafio") != "rb8b7v" {
		t.Errorf("solução enviada com %v", h)
	}
	if p.cabecalhos[1].Get("PJe-Captcha-Token-Acesso") != "acesso123" {
		t.Error("emissão sem o token de acesso")
	}
	if corpo := p.corpos[1]; corpo["criterioDeEmissao"] != "RAIZ_DE_CNPJ" || corpo["numeroDoDocumento"] != "33.000.167" {
		t.Errorf("CNPJ deve ir pela raiz: %v", corpo)
	}
}

func TestEmitir_SemTokenDeAcesso_RepeteODesafio(t *testing.T) {
	p := &portal{semTokenAcesso: true}
	if _, err := p.conector(t).Emitir(context.Background(), consultar(t, cnpjCertidao), resposta); err != nil {
		t.Fatal(err)
	}
	if p.cabecalhos[1].Get("PJe-Captcha-Token-Desafio") != "abc123" {
		t.Error("emissão deveria levar o desafio resolvido")
	}
}

func TestEmitir_CPFVaiComCriterioCPF(t *testing.T) {
	p := &portal{certidao: "certidao-cpf-negativa.json"}
	if _, err := p.conector(t).Emitir(context.Background(), consultar(t, "52998224725"), resposta); err != nil {
		t.Fatal(err)
	}
	if corpo := p.corpos[1]; corpo["criterioDeEmissao"] != "CPF" || corpo["numeroDoDocumento"] != "529.982.247-25" {
		t.Errorf("corpo = %v", corpo)
	}
}

// Risco: erro classificado errado gera nova tentativa inútil, captcha pedido
// de novo sem motivo ou falha sem explicação.
func TestEmitir_ClassificaErros(t *testing.T) {
	casos := map[string]struct {
		p        portal
		esperado error
	}{
		"captcha errado":    {portal{solucao: 498, corpoErro: "{}"}, aplicacao.ErrDesafioInvalido},
		"captcha vencido":   {portal{emissao: 498, corpoErro: "{}"}, aplicacao.ErrDesafioInvalido},
		"dados recusados":   {portal{emissao: 422, corpoErro: `{"mensagem":"CPF inválido"}`}, aplicacao.ErrDadosRecusados},
		"portal fora":       {portal{emissao: 503}, aplicacao.ErrPortalIndisponivel},
		"IP bloqueado":      {portal{solucao: 403, corpoErro: "<html>Request blocked"}, aplicacao.ErrPortalIndisponivel},
		"certidão não abre": {portal{falhasCertidao: 2}, aplicacao.ErrPortalIndisponivel},
		"HTML sem código":   {portal{html: func(string) string { return "<p>manutenção</p>" }}, aplicacao.ErrPortalIndisponivel},
		"HTML mal fechado":  {portal{html: func(string) string { return "<article><p" }}, aplicacao.ErrPortalIndisponivel},
	}
	for nome, caso := range casos {
		t.Run(nome, func(t *testing.T) {
			_, err := caso.p.conector(t).Emitir(context.Background(), consultar(t, cnpjCertidao), resposta)
			if !errors.Is(err, caso.esperado) {
				t.Errorf("erro = %v; esperado %v", err, caso.esperado)
			}
			if nome == "dados recusados" && !strings.HasSuffix(err.Error(), ": CPF inválido") {
				t.Errorf("o advogado deveria ler só o motivo do portal: %v", err)
			}
		})
	}
}

// Risco: uma oscilação depois da emissão custar outro captcha ao advogado.
func TestEmitir_RepeteSoAConsultaDaCertidao(t *testing.T) {
	p := &portal{falhasCertidao: 1}
	if _, err := p.conector(t).Emitir(context.Background(), consultar(t, cnpjCertidao), resposta); err != nil {
		t.Fatal(err)
	}
	if p.consultas != 2 || len(p.corpos) != 2 {
		t.Errorf("consultas = %d, POSTs = %d; esperado 2 e 2", p.consultas, len(p.corpos))
	}
}

// Risco: entregar ao advogado a certidão de outra pessoa.
func TestEmitir_RecusaCertidaoDeOutroDocumentoOuCodigo(t *testing.T) {
	trocas := map[string][2]string{
		"documento":            {"33.000.167", "11.222.333"},
		"código":               {"209.797.793.918", "209.797.793.919"},
		"documento sem classe": {`"documento-pesquisado-certidao">33.000.167`, `"outra">11.222.333`},
	}
	for nome, troca := range trocas {
		p := &portal{html: func(h string) string { return strings.Replace(h, troca[0], troca[1], 1) }}
		c, err := p.conector(t).Emitir(context.Background(), consultar(t, cnpjCertidao), resposta)
		if err == nil || len(c.Conteudo) > 0 {
			t.Errorf("%s trocado: certidão aceita", nome)
		}
	}
}

// Risco: injetar cabeçalho pelo token que volta do navegador, ou gastar
// chamada ao portal com resposta impossível.
func TestEmitir_RespostaMalFormadaNaoChamaOPortal(t *testing.T) {
	for _, r := range []aplicacao.RespostaDesafio{
		{}, {Token: "abc", Resposta: "12345"}, {Token: "abc", Resposta: "12 456"},
		{Token: "a\r\nX: y", Resposta: "abc123"}, {Token: strings.Repeat("a", 513), Resposta: "abc123"},
	} {
		p := &portal{}
		if _, err := p.conector(t).Emitir(context.Background(), consultar(t, cnpjCertidao), r); !errors.Is(err, aplicacao.ErrDesafioInvalido) || len(p.corpos) != 0 {
			t.Errorf("%.20q: erro = %v, chamadas = %d", r.Token, err, len(p.corpos))
		}
	}
}

func TestAceita_RecusaCNPJComLetrasNaRaiz(t *testing.T) {
	c := (&portal{}).conector(t)
	if err := c.Aceita(consultar(t, "12abc34501de35")); !errors.Is(err, aplicacao.ErrDadosRecusados) {
		t.Errorf("erro = %v; esperado ErrDadosRecusados", err)
	}
	if err := c.Aceita(consultar(t, cnpjCertidao)); err != nil {
		t.Errorf("CNPJ numérico recusado: %v", err)
	}
}
