package web_test

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/aplicacao/extracao"
)

func (c *cliente) enviar(t *testing.T, corpo string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, c.base+"/emitir/documento", strings.NewReader(corpo))
	req.Header.Set("Sec-Fetch-Site", c.origem)
	return c.fazer(t, req)
}

const foto = "\xff\xd8\xff\xe0 imagem"

// Risco: a leitura não chegar à tela, ou falhar e deixar o advogado sem saída
// (a digitação é sempre a alternativa).
func TestLerDocumento(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	a.entrar(t, c)
	if _, html := c.get(t, "/emitir"); !strings.Contains(html, "data-ler-documento") || !strings.Contains(html, `name="documento" required`) {
		t.Error("a tela deve oferecer o envio e manter o campo para digitar")
	}
	resp, corpo := c.enviar(t, foto)
	if resp.StatusCode != http.StatusOK || !strings.Contains(corpo, `"documento":"529.982.247-25"`) || !strings.Contains(corpo, `"nome":"ANA SOUZA"`) || !strings.Contains(corpo, `"rg":"28.415.903-7"`) || !strings.Contains(corpo, `"mae":"RITA LIMA"`) {
		t.Errorf("leitura: %d %s", resp.StatusCode, corpo)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Error("resposta com dado pessoal não pode ficar em cache")
	}
	if resp, _ = c.enviar(t, "texto"); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("arquivo de outro tipo: %d", resp.StatusCode)
	}
	if resp, _ = c.enviar(t, foto+strings.Repeat("x", extracao.LimiteArquivo)); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("arquivo grande: %d", resp.StatusCode)
	}
	a.ia.Erro = fmt.Errorf("%w: HTTP 429 interno", aplicacao.ErrExtracaoIndisponivel)
	if resp, corpo = c.enviar(t, foto); resp.StatusCode != http.StatusBadGateway || !strings.Contains(corpo, "Digite") || strings.Contains(corpo, "429") {
		t.Errorf("IA fora do ar: %d %s", resp.StatusCode, corpo)
	}
}

// Risco: alguém sem conta, ou outro site, gastar a cota da IA.
func TestLerDocumento_SoAdvogadoLogadoNoProprioSite(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	if resp, _ := c.enviar(t, foto); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("sem login: %d", resp.StatusCode)
	}
	a.entrar(t, c)
	c.origem = "cross-site"
	if resp, _ := c.enviar(t, foto); resp.StatusCode != http.StatusForbidden {
		t.Errorf("de outro site: %d", resp.StatusCode)
	}
	if a.ia.Chamadas != 0 {
		t.Errorf("a IA foi chamada %d vezes", a.ia.Chamadas)
	}
}

// Risco: o alarme da IA disparar por falha nossa ou por conexão que caiu, e o
// operador procurar o problema na Cloudflare.
func TestLerDocumento_SoFalhaDaIAContaNoAlarme(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	a.entrar(t, c)

	a.ia.Erro = errors.New("banco fora do ar")
	if resp, corpo := c.enviar(t, foto); resp.StatusCode != http.StatusBadGateway || strings.Contains(corpo, "banco") {
		t.Errorf("falha interna: %d %s", resp.StatusCode, corpo)
	}
	if l := a.log.texto(); !strings.Contains(l, "level=ERROR") || strings.Contains(l, "level=WARN") {
		t.Errorf("falha interna deve ir para o alarme de erros:\n%s", l)
	}

	// Envio interrompido: o corpo termina antes do tamanho anunciado.
	antes := strings.Count(a.log.texto(), "level=ERROR")
	u, _ := url.Parse(c.base)
	conexao, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer conexao.Close()
	fmt.Fprintf(conexao, "POST /emitir/documento HTTP/1.1\r\nHost: %s\r\nSec-Fetch-Site: same-origin\r\nContent-Length: 1000\r\n", u.Host)
	for _, k := range c.http.Jar.Cookies(u) {
		fmt.Fprintf(conexao, "Cookie: %s=%s\r\n", k.Name, k.Value)
	}
	fmt.Fprintf(conexao, "\r\n%s", foto)
	_ = conexao.(*net.TCPConn).CloseWrite()
	resp, err := http.ReadResponse(bufio.NewReader(conexao), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || a.ia.Chamadas != 1 {
		t.Errorf("envio interrompido: %d, IA chamada %d vezes", resp.StatusCode, a.ia.Chamadas)
	}
	if l := a.log.texto(); strings.Contains(l, "level=WARN") || strings.Count(l, "level=ERROR") != antes {
		t.Errorf("envio interrompido não deve contar em alarme:\n%s", l)
	}
}
