package ia_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/infra/ia"
)

func servidor(t *testing.T, h http.HandlerFunc) *ia.Cloudflare {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &ia.Cloudflare{Cliente: srv.Client(), URLBase: srv.URL, Conta: "conta1", Token: "tok", Modelo: "@cf/modelo"}
}

func resposta(texto string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": texto}}}})
	return string(b)
}

// Risco: o pedido sair fora do formato da API, ou o modelo gastar a cota
// gratuita raciocinando.
func TestExtrair_Imagem(t *testing.T) {
	c := servidor(t, func(w http.ResponseWriter, r *http.Request) {
		corpo, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/accounts/conta1/ai/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("pedido para %s com %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		for _, trecho := range []string{`"url":"data:image/png;base64,YWJj"`, `"enable_thinking":false`, `"model":"@cf/modelo"`} {
			if !strings.Contains(string(corpo), trecho) {
				t.Errorf("corpo sem %s: %s", trecho, corpo)
			}
		}
		_, _ = io.WriteString(w, resposta("```json\n{\"documento\":\"529.982.247-25\",\"nome\":\"ANA\",\"rg\":\"28.415.903-7\",\"mae\":\"RITA\",\"nascimento\":\"14/03/1981\"}\n```"))
	})
	d, err := c.Extrair(context.Background(), aplicacao.Arquivo{Tipo: "image/png", Conteudo: []byte("abc")})
	if err != nil || d != (aplicacao.DadosExtraidos{Documento: "529.982.247-25", Nome: "ANA", RG: "28.415.903-7", Mae: "RITA", Nascimento: "14/03/1981"}) {
		t.Errorf("%+v, %v", d, err)
	}
}

// Risco: contrato longo estourar a cota, ou PDF digitalizado virar erro do sistema.
func TestExtrair_PDF(t *testing.T) {
	for nome, c := range map[string]struct {
		markdown string
		chat     bool
	}{
		"com texto":  {`{"result":[{"format":"markdown","data":"CNPJ 11.222.333/0001-81 ` + strings.Repeat("é", 50_000) + `"}]}`, true},
		"sem imagem": {`{"result":[{"format":"markdown","data":" "}]}`, false},
		"protegido":  {`{"result":[{"format":"error","error":"x"}]}`, false},
	} {
		chat := false
		e := servidor(t, func(w http.ResponseWriter, r *http.Request) {
			corpo, _ := io.ReadAll(r.Body)
			if strings.HasSuffix(r.URL.Path, "/ai/tomarkdown") {
				if !strings.Contains(string(corpo), "%PDF") {
					t.Errorf("%s: PDF não foi enviado", nome)
				}
				_, _ = io.WriteString(w, c.markdown)
				return
			}
			chat = true
			if len(corpo) > 30_000 {
				t.Errorf("%s: texto não foi cortado (%d bytes)", nome, len(corpo))
			}
			_, _ = io.WriteString(w, resposta(`{"documento":"11.222.333/0001-81","nome":"AURORA LTDA"}`))
		})
		d, err := e.Extrair(context.Background(), aplicacao.Arquivo{Tipo: "application/pdf", Conteudo: []byte("%PDF-1.4")})
		if err != nil || chat != c.chat || (d.Nome != "") != c.chat {
			t.Errorf("%s: %+v, %v, chamou o modelo = %v", nome, d, err, chat)
		}
	}
}

// Risco: cota esgotada ou resposta estranha derrubar a tela, ou a chave e os
// dados do documento irem para o log dentro do erro.
func TestExtrair_FalhasViramIndisponivelSemVazar(t *testing.T) {
	for nome, h := range map[string]http.HandlerFunc{
		"cota": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"errors":[{"code":3036,"message":"ANA 529"}]}`)
		},
		"fora do formato": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, resposta("ANA 529")) },
		"sem escolha":     func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{}`) },
		"html":            func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `<html>ANA 529`) },
	} {
		_, err := servidor(t, h).Extrair(context.Background(), aplicacao.Arquivo{Tipo: "image/png", Conteudo: []byte("x")})
		if !errors.Is(err, aplicacao.ErrExtracaoIndisponivel) || strings.Contains(err.Error(), "ANA") || strings.Contains(err.Error(), "tok") {
			t.Errorf("%s: erro = %v", nome, err)
		}
	}
}

// Risco: a CNH digital, documento muito comum, não ser lida. O PDF dela traz os
// avisos em texto e os dados do titular só em imagem.
func TestExtrair_PDFComDadosEmImagem(t *testing.T) {
	pdf, err := os.ReadFile("testdata/cnh_digital.pdf")
	if err != nil {
		t.Fatal(err)
	}
	for nome, c := range map[string]struct {
		texto   string
		imagens int
	}{
		"só avisos em texto": {"MODELO FICTICIO Documento assinado 2200-2/2001", 3},
		"sem texto":          {"", 3},
		"CPF no texto":       {"CPF 529.982.247-25", 0},
		"CNPJ com letras":    {"CNPJ 12.ABC.345/01DE-35", 0},
	} {
		e := servidor(t, func(w http.ResponseWriter, r *http.Request) {
			corpo, _ := io.ReadAll(r.Body)
			if strings.HasSuffix(r.URL.Path, "/ai/tomarkdown") {
				_, _ = io.WriteString(w, `{"result":[{"format":"markdown","data":"`+c.texto+`"}]}`)
				return
			}
			if n := strings.Count(string(corpo), "data:image/jpeg;base64,/9j/"); n != c.imagens {
				t.Errorf("%s: %d imagens enviadas; esperado %d", nome, n, c.imagens)
			}
			_, _ = io.WriteString(w, resposta(`{"documento":"529.982.247-25","nome":"JOAO"}`))
		})
		if d, err := e.Extrair(context.Background(), aplicacao.Arquivo{Tipo: "application/pdf", Conteudo: pdf}); err != nil || d.Nome != "JOAO" {
			t.Errorf("%s: %+v, %v", nome, d, err)
		}
	}
}
