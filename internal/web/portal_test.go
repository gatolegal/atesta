package web_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/aplicacao/testes"
)

func conectorFisico() aplicacao.Conector {
	return &testes.ConectorNoPortal{ConectorFalso: testes.ConectorFalso{Cod: "fisico"}}
}

// Risco: o nome do consultado passar pelo Atesta, o tribunal receber dados
// trocados, ou a CSP barrar o envio (ou liberar mais do que o tribunal).
func TestEmissaoNoPortal_FormularioVaiDiretoAoTribunal(t *testing.T) {
	a := novoAmbiente(t, "", conectorFisico(), &testes.ConectorNoPortal{ConectorFalso: testes.ConectorFalso{Cod: "mesmo-site"}})
	c := a.cliente(t)
	a.entrar(t, c)
	c.post(t, "/conectores", url.Values{"conector": {"fisico", "novo"}})
	caminho := a.pedir(t, c)

	resp, html := c.get(t, caminho)
	form := regexp.MustCompile(`(?s)<form[^>]*action="https://tribunal\.exemplo/emitir".*?</form>`).FindString(html)
	if form == "" {
		t.Fatalf("pedido sem o formulário do tribunal:\n%s", html)
	}
	for _, trecho := range []string{`method="post"`, `target="_blank"`, `name="doc" value="529.982.247-25"`, `name="nome"`, "required"} {
		if !strings.Contains(form, trecho) {
			t.Errorf("formulário sem %s:\n%s", trecho, form)
		}
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self' https://tribunal.exemplo;") {
		t.Errorf("CSP = %q", csp)
	}
	// Recarregar a página apagaria o nome que o advogado está digitando.
	if strings.Contains(html, `http-equiv="refresh"`) || !strings.Contains(html, "data-atualizar") {
		t.Error("página com formulário deve atualizar só o andamento")
	}

	if err := a.emi.Processar(context.Background(), strings.TrimPrefix(caminho, "/pedidos/")); err != nil {
		t.Fatal(err)
	}
	_, html = c.get(t, caminho)
	if !strings.Contains(html, "https://tribunal.exemplo/emitir") || strings.Contains(html, "data-atualizar") {
		t.Error("depois do e-mail, o formulário continua disponível e a página para de atualizar")
	}

	intruso := a.cliente(t)
	a.entrarComo(t, intruso, "bia@adv.br")
	if resp, html = intruso.get(t, caminho); resp.StatusCode != http.StatusNotFound || strings.Contains(html, "529.982.247-25") {
		t.Errorf("intruso viu o formulário com o CPF: %d", resp.StatusCode)
	}
}

// Risco: pedido sem certidão nenhuma aparecer como "Certidões enviadas".
func TestSoEmissaoNoPortal_TelaNaoDizQueEnviou(t *testing.T) {
	a := novoAmbiente(t, "", conectorFisico())
	c := a.cliente(t)
	a.entrar(t, c)
	c.post(t, "/conectores", url.Values{"conector": {"fisico"}})
	caminho := a.pedir(t, c)
	if err := a.emi.Processar(context.Background(), strings.TrimPrefix(caminho, "/pedidos/")); err != nil {
		t.Fatal(err)
	}
	if _, html := c.get(t, caminho); strings.Contains(html, "Certidões enviadas") || strings.Contains(html, "Enviamos tudo") {
		t.Error("tela diz que enviou certidões que o advogado ainda vai emitir")
	}
}
