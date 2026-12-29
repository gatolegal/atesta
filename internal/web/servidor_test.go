package web_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/aplicacao/autenticacao"
	"github.com/gatolegal/atesta/internal/aplicacao/emissao"
	"github.com/gatolegal/atesta/internal/aplicacao/extracao"
	"github.com/gatolegal/atesta/internal/aplicacao/perfil"
	"github.com/gatolegal/atesta/internal/aplicacao/testes"
	"github.com/gatolegal/atesta/internal/dominio/advogado"
	"github.com/gatolegal/atesta/internal/infra/memoria"
	"github.com/gatolegal/atesta/internal/web"
)

type ambiente struct {
	srv   *httptest.Server
	caixa *memoria.Caixa
	tst   *testes.ConectorFalso
	emi   *emissao.Servico
	ia    *testes.ExtratorFalso
	log   *registro
}

// registro guarda o log; o servidor escreve em outras goroutines.
type registro struct {
	mu sync.Mutex
	b  strings.Builder
}

func (r *registro) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.Write(p)
}

func (r *registro) texto() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.String()
}

func novoAmbiente(t *testing.T, segredoOrigem string, extras ...aplicacao.Conector) *ambiente {
	t.Helper()
	reg := &registro{}
	log := slog.New(slog.NewTextHandler(reg, nil))
	banco := memoria.NovoBanco(time.Now)
	caixa := &memoria.Caixa{}
	tst := &testes.ConectorFalso{Cod: "tst", ComDesafio: true}
	cat := aplicacao.NovoCatalogo(append(extras, tst, &testes.ConectorFalso{Cod: "novo"})...)

	emi := &emissao.Servico{
		Catalogo: cat, Pedidos: banco.Pedidos(), Advogados: banco, Armazenamento: banco.Arquivos(),
		Fila: &memoria.Fila{}, Mensageiro: caixa, Limitador: banco, Agora: time.Now, NovoID: aplicacao.NovoID, Log: log, Tentativas: 1,
	}
	a := &ambiente{caixa: caixa, tst: tst, emi: emi, log: reg, ia: &testes.ExtratorFalso{Dados: aplicacao.DadosExtraidos{Documento: "52998224725", Nome: "ANA SOUZA", RG: "28.415.903-7", Mae: "RITA LIMA"}}}
	for _, email := range []string{"ana@adv.br", "bia@adv.br"} { // cadastro fechado
		adv, _ := advogado.Novo(aplicacao.NovoID(), email, []string{"tst"}, time.Now())
		_ = banco.Criar(context.Background(), adv)
	}
	nova, _ := advogado.Novo(aplicacao.NovoID(), "nova@adv.br", nil, time.Now()) // como sai de cmd/cadastrar
	_ = banco.Criar(context.Background(), nova)
	a.srv = httptest.NewUnstartedServer(nil)
	urlBase := "http://" + a.srv.Listener.Addr().String()
	s := &web.Servidor{
		Autenticacao: &autenticacao.Servico{
			Advogados: banco, Tokens: banco.Tokens(), Sessoes: banco.Sessoes(), Limitador: banco,
			Mensageiro: caixa, Agora: time.Now, URLBase: urlBase,
		},
		Emissao: emi, Perfil: &perfil.Servico{Advogados: banco, Catalogo: cat}, Catalogo: cat,
		Extracao: &extracao.Servico{Extrator: a.ia, Limitador: banco, Log: log},
		Log:      log, URLBase: urlBase, SegredoOrigem: segredoOrigem,
	}
	h, err := s.Rotas()
	if err != nil {
		t.Fatal(err)
	}
	a.srv.Config.Handler = h
	a.srv.Start()
	t.Cleanup(a.srv.Close)
	return a
}

// cliente simula um navegador: guarda cookies, não segue redirecionamentos
// e manda os cabeçalhos Sec-Fetch-Site que os navegadores atuais enviam.
type cliente struct {
	http   *http.Client
	base   string
	origem string
}

func (a *ambiente) cliente(t *testing.T) *cliente {
	jar, _ := cookiejar.New(nil)
	return &cliente{
		http: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		base: a.srv.URL, origem: "same-origin",
	}
}

func (c *cliente) get(t *testing.T, caminho string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, c.base+caminho, nil)
	return c.fazer(t, req)
}

func (c *cliente) post(t *testing.T, caminho string, form url.Values) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, c.base+caminho, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", c.origem)
	return c.fazer(t, req)
}

func (c *cliente) fazer(t *testing.T, req *http.Request) (*http.Response, string) {
	t.Helper()
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	corpo, _ := io.ReadAll(resp.Body)
	return resp, string(corpo)
}

var regexLink = regexp.MustCompile(`(/entrar/confirmar\?token=[^\s]+)`)

func (a *ambiente) entrar(t *testing.T, c *cliente) {
	t.Helper()
	a.entrarComo(t, c, "ana@adv.br")
}

func (a *ambiente) entrarComo(t *testing.T, c *cliente, email string) {
	t.Helper()
	c.post(t, "/entrar", url.Values{"email": {email}})
	msgs := a.caixa.Todas()
	link := regexLink.FindString(msgs[len(msgs)-1].Texto)
	u, _ := url.Parse(link)
	resp, _ := c.post(t, "/entrar/confirmar", url.Values{"token": {u.Query().Get("token")}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/emitir" {
		t.Fatalf("login falhou: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestFluxoCompleto_LoginEmissaoComCaptcha(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	a.entrar(t, c)

	caminho := a.pedir(t, c)
	resp, html := c.get(t, caminho+"/captchas")
	if resp.StatusCode != 200 || !strings.Contains(html, `name="token" value="tok-tst"`) || !strings.Contains(html, `data-caracteres="6"`) {
		t.Fatalf("tela de captcha incompleta: %d", resp.StatusCode)
	}
	_, html = c.get(t, caminho)
	if !strings.Contains(html, caminho+"/captchas") || strings.Contains(html, `http-equiv="refresh"`) {
		t.Error("pedido com captcha pendente deve oferecer continuar, sem recarregar sozinho")
	}
	resp, _ = c.post(t, caminho+"/captchas", url.Values{"codigo": {"tst"}, "token": {"tok-tst"}, "resposta": {"abc123"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != caminho+"/captchas" {
		t.Fatalf("captcha: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, _ = c.get(t, caminho+"/captchas")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != caminho {
		t.Fatalf("fim da fila: %d %s; esperado ir para o pedido", resp.StatusCode, resp.Header.Get("Location"))
	}
	if r := a.tst.Respostas(); len(r) != 1 || r[0].Resposta != "abc123" || r[0].Token != "tok-tst" {
		t.Errorf("captcha não chegou ao conector: %+v", r)
	}
	_, html = c.get(t, caminho)
	if !strings.Contains(html, "529********-25") || strings.Contains(html, "529.982.247-25") {
		t.Error("tela do pedido deve mostrar o documento mascarado")
	}
}

// pedir cria um pedido e devolve o caminho dele.
func (a *ambiente) pedir(t *testing.T, c *cliente) string {
	t.Helper()
	resp, _ := c.post(t, "/emitir", url.Values{"documento": {"529.982.247-25"}})
	caminho := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(caminho, "/pedidos/") {
		t.Fatalf("pedido: %d %s", resp.StatusCode, caminho)
	}
	return strings.TrimSuffix(caminho, "/captchas")
}

// Risco: captcha errado levar a uma tela sem saída, ou pular não funcionar.
func TestCaptcha_ErradoMostraOutroEPularSegue(t *testing.T) {
	a := novoAmbiente(t, "")
	a.tst.Erros = []error{aplicacao.ErrDesafioInvalido}
	c := a.cliente(t)
	a.entrar(t, c)
	caminho := a.pedir(t, c)
	resp, html := c.post(t, caminho+"/captchas", url.Values{"codigo": {"tst"}, "token": {"t"}, "resposta": {"errado"}})
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(html, "não conferem") || !strings.Contains(html, `name="token" value="tok-tst"`) {
		t.Errorf("captcha errado: %d; esperado 422 com nova imagem", resp.StatusCode)
	}
	resp, _ = c.post(t, caminho+"/captchas/pular", url.Values{"codigo": {"tst"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("pular: %d", resp.StatusCode)
	}
	if _, html = c.get(t, caminho); !strings.Contains(html, "Pulada") {
		t.Error("pedido deveria mostrar a certidão como pulada")
	}
}

// Risco: pedido que nunca será enviado aparecer como "em andamento", e o
// advogado ficar esperando um e-mail que não vem.
func TestPedidoParadoNoCaptcha_ListaEDetalheConcordam(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	a.entrar(t, c)
	caminho := a.pedir(t, c)
	if _, html := c.get(t, "/pedidos"); !strings.Contains(html, "falta verificação") {
		t.Error("lista deveria avisar que falta verificação")
	}
	a.emi.Agora = func() time.Time { return time.Now().Add(emissao.PrazoCaptcha + time.Minute) }
	if _, html := c.get(t, "/pedidos"); !strings.Contains(html, "expirado") || strings.Contains(html, "em andamento") {
		t.Error("lista deveria mostrar o pedido como expirado")
	}
	if _, html := c.get(t, caminho); !strings.Contains(html, "Pedido expirado") {
		t.Error("detalhe deveria mostrar o pedido como expirado")
	}
	if resp, _ := c.get(t, caminho+"/captchas"); resp.StatusCode != http.StatusGone {
		t.Errorf("captcha de pedido expirado: %d; esperado 410", resp.StatusCode)
	}
}

// Risco: portal fora do ar deixar o advogado preso em um formulário sem imagem.
func TestPortalForaDoAr_OfereceTentarOuPular(t *testing.T) {
	a := novoAmbiente(t, "")
	a.tst.ErroDesafio = aplicacao.ErrPortalIndisponivel
	c := a.cliente(t)
	a.entrar(t, c)
	resp, html := c.get(t, a.pedir(t, c)+"/captchas")
	if resp.StatusCode != http.StatusOK || !strings.Contains(html, "Tentar de novo") || !strings.Contains(html, "Pular esta certidão") {
		t.Errorf("portal fora do ar: %d; esperado as opções de tentar e pular", resp.StatusCode)
	}
	if strings.Contains(html, `name="resposta"`) {
		t.Error("sem imagem não pode haver campo de resposta")
	}
}

// Risco: limite atingido devolver uma tela sem explicação.
func TestLimiteDoPortal_ExplicaAoAdvogado(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	a.entrar(t, c)
	caminho := a.pedir(t, c)
	for range emissao.LimiteChamadasPortais {
		c.get(t, caminho+"/desafios/tst")
	}
	resp, html := c.post(t, caminho+"/captchas", url.Values{"codigo": {"tst"}, "token": {"t"}, "resposta": {"abc123"}})
	if resp.StatusCode != http.StatusTooManyRequests || strings.Count(html, "Muitas consultas") != 1 || !strings.Contains(html, "Pular esta certidão") {
		t.Errorf("limite: %d; esperado 429 com um aviso e a opção de pular", resp.StatusCode)
	}
}

func TestPaginasProtegidas_RedirecionamParaLogin(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	for _, caminho := range []string{"/emitir", "/pedidos", "/conectores", "/pedidos/x", "/pedidos/x/captchas", "/pedidos/x/desafios/tst"} {
		resp, _ := c.get(t, caminho)
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/entrar" {
			t.Errorf("GET %s sem sessão = %d %s", caminho, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	resp, _ := c.post(t, "/emitir", url.Values{"documento": {"529.982.247-25"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("POST /emitir sem sessão = %d", resp.StatusCode)
	}
}

// Risco: um site malicioso dispara emissões ou troca conectores em nome do
// advogado logado (CSRF).
func TestCSRF_RecusaPostDeOutroSite(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	a.entrar(t, c)
	c.origem = "cross-site"
	resp, _ := c.post(t, "/conectores", url.Values{})
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("POST cross-site = %d; esperado 403", resp.StatusCode)
	}
}

// Risco: antivírus/scanner de e-mail abre o link e gasta o token antes do advogado.
func TestLinkMagico_GETNaoConsome(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	c.post(t, "/entrar", url.Values{"email": {"ana@adv.br"}})
	link := regexLink.FindString(a.caixa.Todas()[0].Texto)

	scanner := a.cliente(t)
	scanner.get(t, link)
	scanner.get(t, link)

	u, _ := url.Parse(link)
	resp, _ := c.post(t, "/entrar/confirmar", url.Values{"token": {u.Query().Get("token")}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("link deveria continuar válido depois de GETs: %d", resp.StatusCode)
	}
}

// Risco: XSS refletido pelo campo de documento ou pelo e-mail.
func TestXSS_EntradaEscapada(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	_, html := c.post(t, "/entrar", url.Values{"email": {`"><script>alert(1)</script>`}})
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Error("e-mail refletido sem escape")
	}
	a.entrar(t, c)
	_, html = c.post(t, "/emitir", url.Values{"documento": {`<img src=x onerror=alert(1)>`}})
	if strings.Contains(html, "<img src=x") {
		t.Error("documento refletido sem escape")
	}
}

// Risco: IDOR pela URL do pedido.
func TestPedidoDeOutroAdvogado_404(t *testing.T) {
	a := novoAmbiente(t, "")
	dono := a.cliente(t)
	a.entrar(t, dono)
	caminho := a.pedir(t, dono)

	intruso := a.cliente(t)
	intruso.post(t, "/entrar", url.Values{"email": {"bia@adv.br"}})
	msgs := a.caixa.Todas()
	u, _ := url.Parse(regexLink.FindString(msgs[len(msgs)-1].Texto))
	intruso.post(t, "/entrar/confirmar", url.Values{"token": {u.Query().Get("token")}})

	resp, html := intruso.get(t, caminho)
	if resp.StatusCode != http.StatusNotFound || strings.Contains(html, "529") {
		t.Errorf("intruso viu o pedido: %d", resp.StatusCode)
	}
	if resp, _ = intruso.get(t, caminho+"/captchas"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("intruso abriu os captchas do pedido: %d", resp.StatusCode)
	}
	if resp, _ = intruso.get(t, caminho+"/desafios/tst"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("intruso trocou o captcha do pedido: %d", resp.StatusCode)
	}
	if resp, _ = dono.get(t, caminho+"/desafios/tst"); resp.StatusCode != http.StatusOK {
		t.Errorf("dono não conseguiu trocar a imagem: %d", resp.StatusCode)
	}
	for _, acao := range []string{"/captchas", "/captchas/pular"} {
		if resp, _ = intruso.post(t, caminho+acao, url.Values{"codigo": {"tst"}, "token": {"t"}, "resposta": {"r"}}); resp.StatusCode != http.StatusNotFound {
			t.Errorf("intruso mexeu no pedido (%s): %d", acao, resp.StatusCode)
		}
	}
}

func TestCabecalhosDeSeguranca(t *testing.T) {
	a := novoAmbiente(t, "")
	resp, _ := a.cliente(t).get(t, "/entrar")
	for cabecalho, contem := range map[string]string{
		"Content-Security-Policy": "frame-ancestors 'none'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
	} {
		if !strings.Contains(resp.Header.Get(cabecalho), contem) {
			t.Errorf("%s = %q", cabecalho, resp.Header.Get(cabecalho))
		}
	}
}

// Risco: a assinatura "powered by Gato Legal" sumir ou quebrar nas telas da
// plataforma (texto fora do rodapé, imagem fora do embed ou barrada pela CSP).
func TestAssinaturaGatoLegal_VisivelEServida(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	resp, corpo := c.get(t, "/entrar")
	for _, trecho := range []string{"powered by", `/gatolegal.png"`, `alt="Gato Legal"`} {
		if !strings.Contains(corpo, trecho) {
			t.Errorf("rodapé sem %s", trecho)
		}
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self'") {
		t.Errorf("CSP não libera imagens próprias: %q", csp)
	}
	resp, _ = c.get(t, "/estaticos/gatolegal.png")
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("logo: status %d, tipo %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

// Risco: acesso direto à Function URL, pulando o CloudFront (e o WAF futuro).
func TestOrigemVerificada(t *testing.T) {
	a := novoAmbiente(t, "segredo-do-cloudfront")
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, a.srv.URL+"/entrar", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("sem cabeçalho de origem = %d; esperado 403", resp.StatusCode)
	}
	req.Header.Set(web.CabecalhoOrigem, "segredo-do-cloudfront")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("com cabeçalho de origem = %d; esperado 200", resp.StatusCode)
	}
}

// Risco: advogado novo (conta sem conectores) cai numa tela vazia e não sabe
// o que fazer; ou o guia ativa portais que ele não escolheu.
func TestPrimeiroAcesso_GuiaLevaAPrimeiraEmissao(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	a.entrarComo(t, c, "nova@adv.br")

	resp, html := c.get(t, "/emitir")
	if resp.StatusCode != 200 || !strings.Contains(html, "Bem-vindo ao Atesta") || strings.Contains(html, "checked") {
		t.Fatalf("primeiro acesso deveria mostrar o guia sem portais pré-marcados: %d", resp.StatusCode)
	}

	resp, html = c.post(t, "/conectores", url.Values{"origem": {"guia"}})
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(html, "Escolha ao menos um portal") {
		t.Errorf("guia sem escolha: %d", resp.StatusCode)
	}

	resp, _ = c.post(t, "/conectores", url.Values{"origem": {"guia"}, "conector": {"tst"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/emitir" {
		t.Fatalf("ativar pelo guia deveria seguir para a emissão: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	_, html = c.get(t, "/emitir")
	if !strings.Contains(html, `name="documento"`) || !strings.Contains(html, "Portal tst") {
		t.Error("depois do guia, a tela de emissão deveria trazer o portal ativado")
	}
	_, html = c.get(t, "/guia")
	if !strings.Contains(html, "Guia do Atesta") {
		t.Error("guia deve continuar acessível pelo menu depois do primeiro acesso")
	}
}

// Risco: o advogado ativar um conector sem saber o que a certidão não cobre.
func TestObservacaoDoConector_VisivelNoGuiaENosConectores(t *testing.T) {
	a := novoAmbiente(t, "")
	a.tst.Aviso = "não inclui <físicos>."
	c := a.cliente(t)
	a.entrar(t, c)
	for _, caminho := range []string{"/guia", "/conectores"} {
		if _, corpo := c.get(t, caminho); !strings.Contains(corpo, "não inclui &lt;físicos&gt;.") {
			t.Errorf("%s sem a observação", caminho)
		}
	}
}

// Risco: a caixa "todos" ir no envio como se fosse um portal, ou aparecer sem
// JavaScript, quando não faz nada.
func TestMarcarTodos_NaoVaiNoEnvio(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	a.entrar(t, c)
	for _, caminho := range []string{"/guia", "/conectores"} {
		_, corpo := c.get(t, caminho)
		if !strings.Contains(corpo, `<input type="checkbox" data-marcar-todos>`) || !strings.Contains(corpo, `class="opcao todos" data-com-js hidden>`) {
			t.Errorf("%s: a caixa deve existir, sem name e escondida até o JavaScript rodar", caminho)
		}
	}
}

// Risco: o aviso de conector novo não aparecer, ou insistir depois da escolha.
func TestConectorNovo_AvisaAteOAdvogadoEscolher(t *testing.T) {
	for acao, destino := range map[string]string{"ver": "/conectores#conector-novo", "seguir": "/emitir"} {
		a := novoAmbiente(t, "")
		c := a.cliente(t)
		a.entrar(t, c)
		if _, html := c.get(t, "/emitir"); !strings.Contains(html, "Novo conector disponível") || !strings.Contains(html, `value="novo"`) {
			t.Fatalf("%s: aviso não apareceu", acao)
		}
		resp, _ := c.post(t, "/conectores/novidades", url.Values{"conector": {"novo"}, "acao": {acao}})
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != destino {
			t.Errorf("%s: %d %q; esperado %q", acao, resp.StatusCode, resp.Header.Get("Location"), destino)
		}
		if _, html := c.get(t, "/emitir"); strings.Contains(html, "Novo conector disponível") || !strings.Contains(html, ">Portal tst</li>") {
			t.Errorf("%s: aviso repetido, ou conector em uso perdido", acao)
		}
	}
}

// Risco: redirecionar para um destino forjado no formulário do aviso.
func TestConectorNovo_CodigoForjadoNaoVaiParaODestino(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	a.entrar(t, c)
	resp, _ := c.post(t, "/conectores/novidades", url.Values{"conector": {"//mal.exemplo"}, "acao": {"ver"}})
	if resp.Header.Get("Location") != "/conectores" {
		t.Errorf("Location = %q", resp.Header.Get("Location"))
	}
}

// Risco: depois de um deploy, a página nova rodar com o script antigo do cache.
func TestEstaticos_VersaoNoCaminho(t *testing.T) {
	a := novoAmbiente(t, "")
	c := a.cliente(t)
	_, html := c.get(t, "/entrar")
	caminhos := regexp.MustCompile(`"(/estaticos/[^"]+)"`).FindAllStringSubmatch(html, -1)
	if len(caminhos) < 5 {
		t.Fatalf("estáticos na página = %v", caminhos)
	}
	for _, m := range caminhos {
		resp, _ := c.get(t, m[1])
		if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
			t.Errorf("%s: %d, cache %q", m[1], resp.StatusCode, resp.Header.Get("Cache-Control"))
		}
	}
	// Versão de outro deploy: atende sem guardar, para não fixar o conteúdo errado.
	resp, _ := c.get(t, "/estaticos/outra/app.js")
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("versão antiga: %d, cache %q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}
}
