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

// Risco: o cartão do tribunal que não aceita dados de fora sumir da tela,
// levar o CPF na URL, ampliar a CSP à toa ou ser apagado pela atualização.
func TestEmissaoPorLink_CartaoComDocumentoParaCopiar(t *testing.T) {
	a := novoAmbiente(t, "", &testes.ConectorPorLink{ConectorFalso: testes.ConectorFalso{Cod: "colar"}})
	c := a.cliente(t)
	a.entrar(t, c)
	c.post(t, "/conectores", url.Values{"conector": {"colar", "novo"}})
	caminho := a.pedir(t, c)

	resp, html := c.get(t, caminho)
	for _, trecho := range []string{
		`href="https://colar.exemplo/#/pedir" target="_blank" rel="noopener" data-copiar="529.982.247-25"`,
		"<li>Passo único.</li>", "Aviso do órgão.", "data-atualizar",
	} {
		if !strings.Contains(html, trecho) {
			t.Errorf("cartão sem %s:\n%s", trecho, html)
		}
	}
	if strings.Contains(html, `http-equiv="refresh"`) {
		t.Error("recarregar a página apagaria o aviso de copiado")
	}
	if csp := resp.Header.Get("Content-Security-Policy"); strings.Contains(csp, "colar.exemplo") {
		t.Errorf("um link não precisa de liberação na CSP: %q", csp)
	}

	if err := a.emi.Processar(context.Background(), strings.TrimPrefix(caminho, "/pedidos/")); err != nil {
		t.Fatal(err)
	}
	if _, html = c.get(t, caminho); !strings.Contains(html, "colar.exemplo") || strings.Contains(html, "Enviamos tudo") {
		t.Error("depois do e-mail, o cartão continua e a tela não diz que enviou tudo")
	}

	intruso := a.cliente(t)
	a.entrarComo(t, intruso, "bia@adv.br")
	if resp, html = intruso.get(t, caminho); resp.StatusCode != http.StatusNotFound || strings.Contains(html, "529.982.247-25") {
		t.Errorf("intruso viu o cartão com o CPF: %d", resp.StatusCode)
	}
}

// Risco: o botão do RG ou do nascimento aparecer vazio, sumir de quem precisa
// dele, ou a tela oferecer o e-mail a um site que não o pede.
func TestEmissaoPorLink_SoOfereceCopiarOQueOSitePede(t *testing.T) {
	a := novoAmbiente(t, "", &testes.ConectorPorLink{ConectorFalso: testes.ConectorFalso{Cod: "nasc"}, Lidos: []aplicacao.DadoLido{aplicacao.LidoNascimento}},
		&testes.ConectorPorLink{ConectorFalso: testes.ConectorFalso{Cod: "rg"}, Lidos: []aplicacao.DadoLido{aplicacao.LidoRG, aplicacao.LidoMae}},
		&testes.ConectorPorLink{ConectorFalso: testes.ConectorFalso{Cod: "email"}, PedeEmail: true})
	c := a.cliente(t)
	a.entrar(t, c)
	for cod, quer := range map[string][3]bool{"nasc": {true, false, false}, "rg": {false, true, false}, "email": {false, false, true}} {
		c.post(t, "/conectores", url.Values{"conector": {cod}})
		_, html := c.get(t, a.pedir(t, c))
		// Escondidos até o navegador achar o dado: o servidor não o conhece.
		nascimento := strings.Contains(html, `data-lido="nascimento" data-de="52998224725" data-copiar="" data-rotulo="nascimento" hidden>`)
		rg := strings.Contains(html, `data-lido="rg" data-de="52998224725" data-copiar="" data-rotulo="RG" hidden>`) && strings.Contains(html, `data-rotulo="nome da mãe" hidden>`)
		if got := [3]bool{nascimento, rg, strings.Contains(html, "Copiar meu e-mail")}; got != quer {
			t.Errorf("%s: [nascimento rg e-mail] = %v; esperado %v", cod, got, quer)
		}
	}
}

// Risco: copiar o CNPJ inteiro para um site que só aceita a raiz, ou cortar o CPF.
func TestEmissaoPorLink_CopiaSoARaizDoCNPJ(t *testing.T) {
	a := novoAmbiente(t, "", &testes.ConectorPorLink{ConectorFalso: testes.ConectorFalso{Cod: "raiz"}, RaizCNPJ: true})
	c := a.cliente(t)
	a.entrar(t, c)
	c.post(t, "/conectores", url.Values{"conector": {"raiz"}})
	for documento, quer := range map[string]string{
		"33.000.167/0001-01": `data-copiar="33000167" data-rotulo="Raiz do CNPJ"`,
		"529.982.247-25":     `data-copiar="529.982.247-25" data-rotulo="CPF"`,
	} {
		resp, _ := c.post(t, "/emitir", url.Values{"documento": {documento}})
		if _, html := c.get(t, resp.Header.Get("Location")); !strings.Contains(html, quer) {
			t.Errorf("%s: cartão sem %s:\n%s", documento, quer, html)
		}
	}
}

// Risco: com vários portais, a pessoa não achar a certidão que falta: cartões
// sem nome ou situação no título, todos abertos, ou repetidos na lista de cima.
func TestVariosPortais_UmaLinhaPorCertidao(t *testing.T) {
	a := novoAmbiente(t, "", conectorFisico(), &testes.ConectorPorLink{ConectorFalso: testes.ConectorFalso{Cod: "colar"}})
	c := a.cliente(t)
	a.entrar(t, c)
	c.post(t, "/conectores", url.Values{"conector": {"fisico", "colar", "novo"}})
	_, html := c.get(t, a.pedir(t, c))
	cartoes := regexp.MustCompile(`<details class="portal" name="portal" data-portal="(\w+)">\s*<summary><h3>[^<]+</h3><span class="estado" data-estado>A emitir</span></summary>`).FindAllStringSubmatch(html, -1)
	if len(cartoes) != 2 || cartoes[0][1] != "fisico" || cartoes[1][1] != "colar" {
		t.Errorf("cartões = %v; esperado fisico e colar, fechados:\n%s", cartoes, html)
	}
	if n := strings.Count(html, `<li class="situacao-`); n != 1 {
		t.Errorf("a lista de cima tem %d certidões; esperado só a que o Atesta emite", n)
	}

	c.post(t, "/conectores", url.Values{"conector": {"colar"}})
	if _, html = c.get(t, a.pedir(t, c)); !strings.Contains(html, `data-portal="colar" open>`) {
		t.Error("com um cartão só, ele já deve vir aberto")
	}
}
