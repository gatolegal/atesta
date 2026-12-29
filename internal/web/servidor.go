// Package web é o adaptador HTTP: páginas renderizadas no servidor
// (html/template escapa tudo por padrão) e um pouco de JS sem framework.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/aplicacao/autenticacao"
	"github.com/gatolegal/atesta/internal/aplicacao/emissao"
	"github.com/gatolegal/atesta/internal/aplicacao/extracao"
	"github.com/gatolegal/atesta/internal/aplicacao/perfil"
	"github.com/gatolegal/atesta/internal/dominio/advogado"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
	"github.com/gatolegal/atesta/internal/dominio/documento"
	"github.com/gatolegal/atesta/internal/dominio/pedido"
)

//go:embed modelos/*.html
var modelosFS embed.FS

//go:embed estaticos
var estaticosFS embed.FS

const limiteFormulario = 64 << 10

// Servidor reúne os casos de uso expostos na web.
type Servidor struct {
	Autenticacao  *autenticacao.Servico
	Emissao       *emissao.Servico
	Perfil        *perfil.Servico
	Extracao      *extracao.Servico // nil = envio de documento desligado
	Catalogo      *aplicacao.Catalogo
	Log           *slog.Logger
	URLBase       string
	SegredoOrigem string

	paginas map[string]*template.Template
	versao  string // dos estáticos; muda quando algum arquivo muda
}

// Rotas monta o roteador com os middlewares.
func (s *Servidor) Rotas() (http.Handler, error) {
	estaticos, err := fs.Sub(estaticosFS, "estaticos")
	if err != nil {
		return nil, err
	}
	if s.versao, err = versaoDe(estaticos); err != nil {
		return nil, err
	}
	if err := s.carregarModelos(); err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	arquivos := http.FileServerFS(estaticos)
	mux.Handle("GET /estaticos/{arquivo}", comCache("public, max-age=3600", http.StripPrefix("/estaticos/", arquivos)))
	mux.Handle("GET /estaticos/{versao}/{arquivo}", s.estaticoVersionado(arquivos))
	mux.HandleFunc("GET /saude", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /{$}", s.inicio)

	mux.HandleFunc("GET /entrar", s.formularioEntrar)
	mux.HandleFunc("POST /entrar", s.solicitarLink)
	mux.HandleFunc("GET /entrar/confirmar", s.formularioConfirmar)
	mux.HandleFunc("POST /entrar/confirmar", s.confirmarLink)
	mux.HandleFunc("POST /sair", s.sair)

	mux.Handle("GET /emitir", s.autenticado(s.formularioEmitir))
	mux.Handle("POST /emitir", s.autenticado(s.emitir))
	if s.Extracao != nil {
		mux.Handle("POST /emitir/documento", s.autenticado(s.lerDocumento))
	}
	mux.Handle("GET /pedidos/{id}/desafios/{codigo}", s.autenticado(s.novoDesafio))
	mux.Handle("GET /pedidos", s.autenticado(s.listarPedidos))
	mux.Handle("GET /pedidos/{id}", s.autenticado(s.verPedido))
	mux.Handle("GET /pedidos/{id}/captchas", s.autenticado(s.verCaptcha))
	mux.Handle("POST /pedidos/{id}/captchas", s.autenticado(s.responderCaptcha))
	mux.Handle("POST /pedidos/{id}/captchas/pular", s.autenticado(s.pularCaptcha))
	mux.Handle("GET /guia", s.autenticado(s.guia))
	mux.Handle("GET /conectores", s.autenticado(s.formularioConectores))
	mux.Handle("POST /conectores", s.autenticado(s.salvarConectores))
	mux.Handle("POST /conectores/novidades", s.autenticado(s.dispensarNovidades))

	protecaoCSRF := http.NewCrossOriginProtection()
	if err := protecaoCSRF.AddTrustedOrigin(s.URLBase); err != nil {
		return nil, err
	}
	var h http.Handler = mux
	h = protecaoCSRF.Handler(h)
	h = cabecalhosSeguranca(s.https(), s.tribunais(), h)
	h = origemVerificada(s.SegredoOrigem, h)
	h = registrar(s.Log, h)
	return h, nil
}

// tribunais lista as origens dos portais em que o próprio advogado emite.
func (s *Servidor) tribunais() []string {
	var origens []string
	for _, c := range s.Catalogo.Listar() {
		if p, ok := c.(aplicacao.ConectorNoPortal); ok {
			origens = append(origens, p.Endereco())
		}
	}
	slices.Sort(origens)
	return slices.Compact(origens) // dois conectores podem usar o mesmo site
}

func (s *Servidor) https() bool { return strings.HasPrefix(s.URLBase, "https://") }

func comCache(politica string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", politica)
		h.ServeHTTP(w, r)
	})
}

// estaticoVersionado serve /estaticos/<versão>/<arquivo>. A versão vai no
// caminho porque o CloudFront ignora a query string na chave do cache. Versão
// diferente da atual (página aberta antes ou durante um deploy) é atendida,
// mas sem cache: guardar aqui o conteúdo errado duraria um ano.
func (s *Servidor) estaticoVersionado(arquivos http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		versao, politica := r.PathValue("versao"), "no-store"
		if versao == s.versao {
			politica = "public, max-age=31536000, immutable"
		}
		comCache(politica, http.StripPrefix("/estaticos/"+versao+"/", arquivos)).ServeHTTP(w, r)
	})
}

// versaoDe resume nome e conteúdo dos arquivos.
func versaoDe(arquivos fs.FS) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(arquivos, ".", func(nome string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(arquivos, nome)
		fmt.Fprintf(h, "%s %d\n", nome, len(b))
		h.Write(b)
		return err
	})
	return hex.EncodeToString(h.Sum(nil))[:12], err
}

// --- sessão

func (s *Servidor) nomeCookie() string {
	if s.https() {
		return "__Host-sessao" // exige Secure, Path=/ e nenhum Domain
	}
	return "sessao"
}

func (s *Servidor) gravarSessao(w http.ResponseWriter, valor string, validade time.Duration) {
	// #nosec G124 -- Secure é true sempre que a URL base é https; só fica false em dev (http://localhost).
	http.SetCookie(w, &http.Cookie{
		Name: s.nomeCookie(), Value: valor, Path: "/", MaxAge: int(validade.Seconds()),
		HttpOnly: true, Secure: s.https(), SameSite: http.SameSiteLaxMode,
	})
}

func (s *Servidor) autenticado(h func(http.ResponseWriter, *http.Request, advogado.Advogado)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(s.nomeCookie())
		if err != nil {
			http.Redirect(w, r, "/entrar", http.StatusSeeOther)
			return
		}
		adv, err := s.Autenticacao.Autenticar(r.Context(), c.Value)
		if errors.Is(err, autenticacao.ErrSessaoInvalida) {
			s.gravarSessao(w, "", -time.Second)
			http.Redirect(w, r, "/entrar", http.StatusSeeOther)
			return
		}
		if err != nil {
			s.erroInterno(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h(w, r, adv)
	})
}

// --- páginas públicas

func (s *Servidor) inicio(w http.ResponseWriter, r *http.Request) {
	if _, err := r.Cookie(s.nomeCookie()); err == nil {
		http.Redirect(w, r, "/emitir", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/entrar", http.StatusSeeOther)
}

func (s *Servidor) formularioEntrar(w http.ResponseWriter, r *http.Request) {
	s.renderizar(w, r, http.StatusOK, "entrar", dados{"Titulo": "Entrar"})
}

func (s *Servidor) solicitarLink(w http.ResponseWriter, r *http.Request) {
	if !s.lerFormulario(w, r) {
		return
	}
	email := r.PostFormValue("email")
	err := s.Autenticacao.SolicitarLink(r.Context(), email, s.ipCliente(r))
	switch {
	case errors.Is(err, advogado.ErrEmailInvalido):
		s.renderizar(w, r, http.StatusUnprocessableEntity, "entrar", dados{"Titulo": "Entrar", "Email": email, "Erro": "Confira o e-mail digitado."})
	case errors.Is(err, autenticacao.ErrMuitasTentativas):
		s.renderizar(w, r, http.StatusTooManyRequests, "entrar", dados{"Titulo": "Entrar", "Email": email, "Erro": "Muitos pedidos de link. Aguarde alguns minutos e confira sua caixa de entrada."})
	case err != nil:
		s.erroInterno(w, r, err)
	default:
		s.renderizar(w, r, http.StatusOK, "link-enviado", dados{"Titulo": "Confira seu e-mail", "Email": email})
	}
}

// formularioConfirmar não consome o token: scanners de e-mail abrem links
// sozinhos. Só o POST (clique humano) entra.
func (s *Servidor) formularioConfirmar(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.renderizar(w, r, http.StatusOK, "confirmar", dados{"Titulo": "Entrar", "Token": r.URL.Query().Get("token")})
}

func (s *Servidor) confirmarLink(w http.ResponseWriter, r *http.Request) {
	if !s.lerFormulario(w, r) {
		return
	}
	sessao, _, err := s.Autenticacao.ConfirmarLink(r.Context(), r.PostFormValue("token"))
	if errors.Is(err, autenticacao.ErrLinkInvalido) {
		s.renderizar(w, r, http.StatusUnauthorized, "entrar", dados{"Titulo": "Entrar", "Erro": "Este link expirou ou já foi usado. Peça um novo abaixo."})
		return
	}
	if err != nil {
		s.erroInterno(w, r, err)
		return
	}
	s.gravarSessao(w, sessao, autenticacao.ValidadeSessao)
	http.Redirect(w, r, "/emitir", http.StatusSeeOther)
}

func (s *Servidor) sair(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.nomeCookie()); err == nil {
		_ = s.Autenticacao.Encerrar(r.Context(), c.Value)
	}
	s.gravarSessao(w, "", -time.Second)
	http.Redirect(w, r, "/entrar", http.StatusSeeOther)
}

// --- emissão

type desafioTela struct {
	Codigo, Nome, Token string
	Imagem, Audio       template.URL
	TemAudio            bool
	ExpiraEm            int64
	Caracteres          int
}

// telaDesafio monta o captcha para a página. O áudio (~470 KB) só vai junto
// quando pedido (botão "Ouvir"), para a tela principal carregar rápido no 4G.
func (s *Servidor) telaDesafio(d aplicacao.Desafio, comAudio bool) desafioTela {
	nome := d.CodigoPorta
	if c, ok := s.Catalogo.Buscar(d.CodigoPorta); ok {
		nome = c.Nome()
	}
	t := desafioTela{
		Codigo: d.CodigoPorta, Nome: nome, Token: d.Token, ExpiraEm: d.ExpiraEm.UnixMilli(), TemAudio: len(d.Audio) > 0,
		Caracteres: d.Caracteres,
		// Seguro: o conteúdo é base64 gerado aqui, não texto do usuário.
		Imagem: template.URL("data:" + d.TipoImagem + ";base64," + base64.StdEncoding.EncodeToString(d.Imagem)), // #nosec G203
	}
	if comAudio && len(d.Audio) > 0 {
		t.Audio = template.URL("data:" + d.TipoAudio + ";base64," + base64.StdEncoding.EncodeToString(d.Audio)) // #nosec G203
	}
	return t
}

func (s *Servidor) dadosEmitir(adv advogado.Advogado, documentoDigitado, erro string) dados {
	return dados{
		"Titulo": "Emitir certidões", "Advogado": adv, "Conectores": s.Catalogo.Ativos(adv.ConectoresAtivos),
		"Documento": documentoDigitado, "Erro": erro, "Novidades": s.Perfil.Novidades(adv),
		"LeDocumento": s.Extracao != nil, "LimiteArquivo": extracao.LimiteArquivo,
	}
}

// formularioEmitir mostra o guia enquanto não houver conector ativo (é o caso
// do primeiro acesso: a conta nasce sem conectores).
func (s *Servidor) formularioEmitir(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	if len(s.Catalogo.Ativos(adv.ConectoresAtivos)) == 0 {
		s.guia(w, r, adv)
		return
	}
	s.renderizar(w, r, http.StatusOK, "emitir", s.dadosEmitir(adv, "", ""))
}

func (s *Servidor) emitir(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	if !s.lerFormulario(w, r) {
		return
	}
	doc := r.PostFormValue("documento")
	p, err := s.Emissao.Solicitar(r.Context(), adv, doc)
	switch {
	case errors.Is(err, documento.ErrInvalido):
		s.renderizar(w, r, http.StatusUnprocessableEntity, "emitir", s.dadosEmitir(adv, doc, "CPF ou CNPJ inválido. Confira os números."))
	case errors.Is(err, emissao.ErrSemConectoresAtivos):
		http.Redirect(w, r, "/guia", http.StatusSeeOther)
	case errors.Is(err, emissao.ErrMuitasChamadas):
		s.renderizar(w, r, http.StatusTooManyRequests, "emitir", s.dadosEmitir(adv, doc, "Muitas consultas na última hora. Aguarde alguns minutos."))
	case err != nil:
		s.erroInterno(w, r, err)
	case s.Emissao.AguardaCaptcha(p):
		s.irParaCaptchas(w, r, p.ID)
	default:
		// #nosec G710 -- caminho relativo fixo; o ID é gerado pelo servidor (crypto/rand), não vem do usuário.
		http.Redirect(w, r, "/pedidos/"+p.ID, http.StatusSeeOther)
	}
}

// lerDocumento recebe o arquivo no corpo e devolve o que a IA leu, para o
// advogado conferir. Nada é gravado.
func (s *Servidor) lerDocumento(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	status, resposta := http.StatusOK, map[string]string{}
	conteudo, err := io.ReadAll(http.MaxBytesReader(w, r.Body, extracao.LimiteArquivo))
	if grande := (*http.MaxBytesError)(nil); err != nil && !errors.As(err, &grande) {
		http.Error(w, "envio interrompido", http.StatusBadRequest) // conexão caiu: não é falha nossa nem da IA
		return
	}
	var d extracao.Dados
	if err == nil {
		d, err = s.Extracao.Ler(r.Context(), adv, conteudo)
	}
	if r.Context().Err() != nil {
		return // a aba foi fechada: ninguém espera a resposta, e a IA não falhou
	}
	var grande *http.MaxBytesError
	switch {
	case err == nil:
		resposta["documento"], resposta["nome"], resposta["rg"], resposta["mae"], resposta["nascimento"] = d.Documento, d.Nome, d.RG, d.Mae, d.Nascimento
	case errors.As(err, &grande):
		status, resposta["erro"] = http.StatusRequestEntityTooLarge, fmt.Sprintf("O arquivo passa de %d MB. Envie uma foto ou digite abaixo.", extracao.LimiteArquivo>>20)
	case errors.Is(err, extracao.ErrTipoInvalido):
		status, resposta["erro"] = http.StatusUnsupportedMediaType, "Envie uma foto (JPEG ou PNG) ou um PDF."
	case errors.Is(err, extracao.ErrNadaEncontrado):
		status, resposta["erro"] = http.StatusUnprocessableEntity, "Não encontramos um CPF ou CNPJ legível. Envie uma foto mais nítida ou digite abaixo."
	case errors.Is(err, extracao.ErrMuitasLeituras):
		status, resposta["erro"] = http.StatusTooManyRequests, "Você atingiu o limite de leituras por enquanto. Digite o CPF ou CNPJ abaixo."
	default:
		status, resposta["erro"] = http.StatusBadGateway, "A leitura não está disponível agora. Digite o CPF ou CNPJ abaixo."
		if errors.Is(err, aplicacao.ErrExtracaoIndisponivel) {
			s.Log.WarnContext(r.Context(), "leitura de documento falhou", "evento", "extracao", "erro", err)
		} else { // falha interna (ex.: banco): vai para o alarme de erros, não para o da IA
			s.Log.ErrorContext(r.Context(), "erro interno", "caminho", r.URL.Path, "erro", err)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resposta)
}

// --- captchas do pedido, um por tela

func (s *Servidor) irParaCaptchas(w http.ResponseWriter, r *http.Request, id string) {
	// #nosec G710 -- caminho relativo fixo; o ID é de um pedido já encontrado no banco.
	http.Redirect(w, r, "/pedidos/"+id+"/captchas", http.StatusSeeOther)
}

func (s *Servidor) verCaptcha(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	s.mostrarCaptcha(w, r, adv, http.StatusOK, "")
}

// mostrarCaptcha exibe o próximo captcha ou, se não falta nenhum, o pedido.
func (s *Servidor) mostrarCaptcha(w http.ResponseWriter, r *http.Request, adv advogado.Advogado, status int, erro string) {
	etapa, err := s.Emissao.ProximoCaptcha(r.Context(), adv, r.PathValue("id"))
	if err != nil {
		s.erroCaptcha(w, r, adv, err)
		return
	}
	if etapa == nil {
		// #nosec G710 -- caminho relativo fixo; ProximoCaptcha já confirmou que o pedido existe e é do advogado.
		http.Redirect(w, r, "/pedidos/"+r.PathValue("id"), http.StatusSeeOther)
		return
	}
	s.renderizar(w, r, status, "captcha", dados{
		"Titulo": "Verificação do portal", "Advogado": adv, "Etapa": etapa,
		"Desafio": s.telaDesafio(etapa.Desafio, false), "Erro": erro,
	})
}

func (s *Servidor) responderCaptcha(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	if !s.lerFormulario(w, r) {
		return
	}
	err := s.Emissao.ResponderCaptcha(r.Context(), adv, r.PathValue("id"), r.PostFormValue("codigo"),
		aplicacao.RespostaDesafio{Token: r.PostFormValue("token"), Resposta: r.PostFormValue("resposta")})
	if err != nil {
		s.erroCaptcha(w, r, adv, err)
		return
	}
	s.irParaCaptchas(w, r, r.PathValue("id"))
}

func (s *Servidor) pularCaptcha(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	if !s.lerFormulario(w, r) {
		return
	}
	if err := s.Emissao.PularCaptcha(r.Context(), adv, r.PathValue("id"), r.PostFormValue("codigo")); err != nil {
		s.erroCaptcha(w, r, adv, err)
		return
	}
	s.irParaCaptchas(w, r, r.PathValue("id"))
}

func (s *Servidor) erroCaptcha(w http.ResponseWriter, r *http.Request, adv advogado.Advogado, err error) {
	switch {
	case errors.Is(err, aplicacao.ErrNaoEncontrado):
		s.pedidoNaoEncontrado(w, r, adv)
	case errors.Is(err, aplicacao.ErrDesafioInvalido):
		s.mostrarCaptcha(w, r, adv, http.StatusUnprocessableEntity, "Os caracteres não conferem ou o tempo expirou. Digite os da nova imagem.")
	case errors.Is(err, emissao.ErrMuitasChamadas):
		s.mostrarCaptcha(w, r, adv, http.StatusTooManyRequests, "Muitas consultas a este portal na última hora. Aguarde alguns minutos ou pule esta certidão.")
	case errors.Is(err, aplicacao.ErrConflitoDeVersao): // duas abas ou clique duplo: segue do estado gravado
		s.irParaCaptchas(w, r, r.PathValue("id"))
	case errors.Is(err, emissao.ErrPedidoExpirado):
		s.renderizar(w, r, http.StatusGone, "erro", dados{"Titulo": "Pedido expirado", "Advogado": adv,
			"Mensagem": "Este pedido ficou parado por mais de 24 horas e expirou. Faça uma nova emissão."})
	default:
		s.erroInterno(w, r, err)
	}
}

func (s *Servidor) pedidoNaoEncontrado(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	s.renderizar(w, r, http.StatusNotFound, "erro", dados{"Titulo": "Não encontrado", "Advogado": adv, "Mensagem": "Pedido não encontrado."})
}

func (s *Servidor) novoDesafio(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	d, err := s.Emissao.NovoDesafio(r.Context(), adv, r.PathValue("id"), r.PathValue("codigo"))
	if errors.Is(err, aplicacao.ErrNaoEncontrado) {
		http.NotFound(w, r)
		return
	}
	if errors.Is(err, emissao.ErrMuitasChamadas) {
		http.Error(w, err.Error(), http.StatusTooManyRequests)
		return
	}
	if err != nil {
		s.Log.WarnContext(r.Context(), "novo captcha falhou", "erro", err)
		http.Error(w, "portal indisponível", http.StatusBadGateway)
		return
	}
	t := s.telaDesafio(d, r.URL.Query().Has("audio"))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"token": t.Token, "imagem": t.Imagem, "audio": t.Audio, "expiraEm": t.ExpiraEm})
}

// --- pedidos

func (s *Servidor) listarPedidos(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	pedidos, err := s.Emissao.Listar(r.Context(), adv, 20)
	if err != nil {
		s.erroInterno(w, r, err)
		return
	}
	situacoes := make(map[string]string, len(pedidos))
	for _, p := range pedidos {
		situacoes[p.ID] = s.situacaoPedido(p)
	}
	s.renderizar(w, r, http.StatusOK, "pedidos", dados{"Titulo": "Pedidos", "Advogado": adv, "Pedidos": pedidos, "Situacoes": situacoes})
}

func (s *Servidor) situacaoPedido(p *pedido.Pedido) string {
	switch {
	case p.EnviadoEm != nil:
		return "enviado"
	case s.Emissao.Expirado(p):
		return "expirado"
	case s.Emissao.AguardaCaptcha(p):
		return "falta verificação"
	default:
		return "em andamento"
	}
}

func (s *Servidor) verPedido(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	p, err := s.Emissao.Buscar(r.Context(), adv, r.PathValue("id"))
	if errors.Is(err, aplicacao.ErrNaoEncontrado) {
		s.pedidoNaoEncontrado(w, r, adv)
		return
	}
	if err != nil {
		s.erroInterno(w, r, err)
		return
	}
	aguarda := s.Emissao.AguardaCaptcha(p)
	formularios, roteiros := s.emissoesNoPortal(p)
	noPortal := len(formularios)+len(roteiros) > 0
	// Com cartão de tribunal na tela, recarregar apagaria o nome digitado ou o
	// aviso de copiado: o app.js atualiza só o andamento.
	andando := p.EnviadoEm == nil && !aguarda
	s.renderizar(w, r, http.StatusOK, "pedido", dados{
		"Titulo": "Pedido", "Advogado": adv, "Pedido": p, "AguardaCaptcha": aguarda, "Expirado": s.Emissao.Expirado(p),
		"Formularios": formularios, "Roteiros": roteiros, "NoPortal": noPortal, "CartaoUnico": len(formularios)+len(roteiros) == 1, "Atualizar": andando && !noPortal, "AtualizarAndamento": andando && noPortal,
	})
}

// cartaoTela identifica o cartão de uma certidão que o advogado emite.
type cartaoTela struct{ Codigo, Nome, Curto string }

func novoCartao(c aplicacao.Conector) cartaoTela {
	return cartaoTela{Codigo: c.Codigo(), Nome: c.Nome(), Curto: aplicacao.NomeCurto(c)}
}

type formularioTela struct {
	cartaoTela
	aplicacao.FormularioPortal
}

type roteiroTela struct {
	cartaoTela
	aplicacao.RoteiroPortal
	Copiar, Rotulo string // o que o botão copia, ex.: o CNPJ
}

func novoRoteiro(c aplicacao.ConectorPorLink, cons consultado.Consultado) roteiroTela {
	d := cons.Documento
	t := roteiroTela{cartaoTela: novoCartao(c), RoteiroPortal: c.Roteiro(cons), Copiar: d.Formatado(), Rotulo: d.Tipo().String()}
	if t.RaizCNPJ && !d.EhPessoaFisica() {
		t.Copiar, t.Rotulo = d.Numero()[:8], "Raiz do CNPJ"
	}
	return t
}

// emissoesNoPortal monta os cartões das certidões que o próprio advogado emite.
func (s *Servidor) emissoesNoPortal(p *pedido.Pedido) (formularios []formularioTela, roteiros []roteiroTela) {
	for _, e := range p.Emissoes {
		if e.Situacao != pedido.NoPortal {
			continue
		}
		c, _ := s.Catalogo.Buscar(e.Conector)
		switch portal := c.(type) {
		case aplicacao.ConectorNoPortal:
			formularios = append(formularios, formularioTela{cartaoTela: novoCartao(portal), FormularioPortal: portal.Formulario(p.Consultado)})
		case aplicacao.ConectorPorLink:
			roteiros = append(roteiros, novoRoteiro(portal, p.Consultado))
		}
	}
	return formularios, roteiros
}

// --- conectores

func (s *Servidor) formularioConectores(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	s.renderizar(w, r, http.StatusOK, "conectores", s.dadosConectores(adv, false))
}

func (s *Servidor) salvarConectores(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	if !s.lerFormulario(w, r) {
		return
	}
	if r.PostFormValue("origem") == "guia" && len(r.PostForm["conector"]) == 0 {
		d := s.dadosGuia(adv)
		d["Erro"] = "Escolha ao menos um portal para continuar."
		s.renderizar(w, r, http.StatusUnprocessableEntity, "guia", d)
		return
	}
	adv, err := s.Perfil.ConfigurarConectores(r.Context(), adv, r.PostForm["conector"])
	if errors.Is(err, perfil.ErrConectorInexistente) {
		http.Error(w, "conector inexistente", http.StatusBadRequest)
		return
	}
	if err != nil {
		s.erroInterno(w, r, err)
		return
	}
	// Vindo do guia, segue direto para a primeira emissão (menos cliques).
	if r.PostFormValue("origem") == "guia" && len(adv.ConectoresAtivos) > 0 {
		http.Redirect(w, r, "/emitir", http.StatusSeeOther)
		return
	}
	s.renderizar(w, r, http.StatusOK, "conectores", s.dadosConectores(adv, true))
}

// dispensarNovidades encerra o aviso de conector novo, qualquer que seja a
// escolha, e leva à configuração ou de volta à emissão.
func (s *Servidor) dispensarNovidades(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	if !s.lerFormulario(w, r) {
		return
	}
	novos := r.PostForm["conector"]
	if err := s.Perfil.DispensarNovidades(r.Context(), adv, novos); err != nil {
		s.erroInterno(w, r, err)
		return
	}
	destino := "/emitir"
	if r.PostFormValue("acao") == "ver" {
		destino = "/conectores"
		if len(novos) > 0 {
			if c, ok := s.Catalogo.Buscar(novos[0]); ok {
				destino += "#conector-" + c.Codigo() // destaca o conector novo
			}
		}
	}
	http.Redirect(w, r, destino, http.StatusSeeOther) // #nosec G710 -- caminho fixo + código conferido no catálogo
}

// guia explica como configurar e usar o primeiro conector.
func (s *Servidor) guia(w http.ResponseWriter, r *http.Request, adv advogado.Advogado) {
	s.renderizar(w, r, http.StatusOK, "guia", s.dadosGuia(adv))
}

func (s *Servidor) dadosGuia(adv advogado.Advogado) dados {
	d := s.dadosConectores(adv, false)
	d["Titulo"] = "Guia"
	d["LeDocumento"] = s.Extracao != nil
	d["PrimeiroAcesso"] = len(s.Catalogo.Ativos(adv.ConectoresAtivos)) == 0
	return d
}

type conectorTela struct {
	Codigo, Nome, Observacao string
	Ativo, Captcha, NoPortal bool
}

func (s *Servidor) dadosConectores(adv advogado.Advogado, salvo bool) dados {
	var lista []conectorTela
	for _, c := range s.Catalogo.Listar() {
		lista = append(lista, conectorTela{
			Codigo: c.Codigo(), Nome: c.Nome(), Observacao: aplicacao.Observacao(c),
			Ativo:   contem(adv.ConectoresAtivos, c.Codigo()),
			Captcha: c.Desafio() == aplicacao.DesafioCaptcha, NoPortal: c.Desafio() == aplicacao.EmissaoNoPortal,
		})
	}
	return dados{"Titulo": "Conectores", "Advogado": adv, "Conectores": lista, "Salvo": salvo}
}

// --- utilidades

type dados map[string]any

func (s *Servidor) lerFormulario(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limiteFormulario)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return false
	}
	return true
}

func (s *Servidor) erroInterno(w http.ResponseWriter, r *http.Request, err error) {
	s.Log.ErrorContext(r.Context(), "erro interno", "caminho", r.URL.Path, "erro", err)
	s.renderizar(w, r, http.StatusInternalServerError, "erro", dados{"Titulo": "Erro", "Mensagem": "Algo deu errado do nosso lado. Tente de novo em instantes."})
}

func contem(lista []string, valor string) bool {
	for _, v := range lista {
		if v == valor {
			return true
		}
	}
	return false
}

var fusoBrasilia = time.FixedZone("BRT", -3*60*60)

var funcoes = template.FuncMap{
	"dataHora": func(t time.Time) string { return t.In(fusoBrasilia).Format("02/01/2006 15:04") },
	"situacao": func(s pedido.Situacao) string {
		return map[pedido.Situacao]string{pedido.Pendente: "Emitindo…", pedido.Emitida: "Emitida", pedido.Falhou: "Falhou", pedido.Pulada: "Pulada",
			pedido.NoPortal: "No site do órgão"}[s]
	},
	"nomeCurto": aplicacao.NomeCurto,
	"nomeConector": func(c *aplicacao.Catalogo, codigo string) string {
		if conector, ok := c.Buscar(codigo); ok {
			return conector.Nome()
		}
		return codigo
	},
}

func (s *Servidor) estatico(arquivo string) string {
	return "/estaticos/" + s.versao + "/" + arquivo
}

func (s *Servidor) carregarModelos() error {
	paginas := []string{"entrar", "link-enviado", "confirmar", "emitir", "captcha", "pedido", "pedidos", "conectores", "guia", "erro"}
	s.paginas = make(map[string]*template.Template, len(paginas))
	for _, p := range paginas {
		t, err := template.New("base.html").Funcs(funcoes).Funcs(template.FuncMap{"estatico": s.estatico}).ParseFS(modelosFS, "modelos/base.html", "modelos/"+p+".html")
		if err != nil {
			return err
		}
		s.paginas[p] = t
	}
	return nil
}

func (s *Servidor) renderizar(w http.ResponseWriter, r *http.Request, status int, pagina string, d dados) {
	d["Catalogo"] = s.Catalogo
	t, ok := s.paginas[pagina]
	if !ok {
		s.Log.ErrorContext(r.Context(), "página inexistente", "pagina", pagina)
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	var b strings.Builder
	if err := t.Execute(&b, d); err != nil {
		s.Log.ErrorContext(r.Context(), "falha ao renderizar", "pagina", pagina, "erro", err)
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(b.String()))
}
