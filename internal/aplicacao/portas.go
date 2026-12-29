// Package aplicacao define as portas (interfaces) que os casos de uso usam.
// Os adaptadores concretos (AWS, memória, portais) ficam em internal/infra e
// internal/conectores, e dependem destas interfaces, nunca o contrário.
package aplicacao

import (
	"context"
	"errors"
	"time"

	"github.com/gatolegal/atesta/internal/dominio/advogado"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
	"github.com/gatolegal/atesta/internal/dominio/pedido"
)

// Erros que os conectores devolvem. A classificação decide se há nova
// tentativa (ErrPortalIndisponivel) ou se a falha vai direto ao advogado.
var (
	ErrDesafioInvalido    = errors.New("resposta do captcha incorreta ou expirada")
	ErrPortalIndisponivel = errors.New("portal indisponível no momento")
	ErrDadosRecusados     = errors.New("portal recusou os dados do consultado")
	ErrSoNoPortal         = errors.New("certidão emitida só no site do órgão")
)

// Erros de persistência.
var (
	ErrNaoEncontrado    = errors.New("registro não encontrado")
	ErrConflitoDeVersao = errors.New("registro alterado por outro processo")
)

// TipoDesafio diz se o portal exige alguma ação humana antes de emitir.
type TipoDesafio int

const (
	SemDesafio TipoDesafio = iota
	DesafioCaptcha
	// EmissaoNoPortal: o portal não atende programas; o advogado emite no site
	// (ConectorNoPortal ou ConectorPorLink) e o PDF fica com ele.
	EmissaoNoPortal
)

// Desafio é um captcha obtido do portal, exibido ao advogado.
type Desafio struct {
	Token       string
	Imagem      []byte
	TipoImagem  string // ex.: image/jpeg
	Audio       []byte // opcional (acessibilidade)
	TipoAudio   string // ex.: audio/wav
	ExpiraEm    time.Time
	CodigoPorta string // conector que gerou o desafio
	Caracteres  int    // tamanho fixo da resposta (a tela envia sozinha); 0 = desconhecido
}

// RespostaDesafio é o que o advogado digitou para um desafio.
type RespostaDesafio struct {
	Token    string
	Resposta string
}

// Conector emite a certidão de um portal. Adicionar um portal = implementar
// esta interface em um pacote novo e registrá-lo no Catalogo.
type Conector interface {
	Codigo() string
	Nome() string
	Desafio() TipoDesafio
	Emitir(ctx context.Context, c consultado.Consultado, r RespostaDesafio) (certidao.Certidao, error)
}

// ConectorComDesafio é implementado pelos conectores com Desafio() == DesafioCaptcha.
type ConectorComDesafio interface {
	Conector
	// NovoDesafio recebe o consultado porque há portal que amarra o captcha à pesquisa.
	NovoDesafio(ctx context.Context, c consultado.Consultado) (Desafio, error)
}

// ConectorNoPortal é implementado pelos conectores com Desafio() ==
// EmissaoNoPortal cujo site aceita o formulário já preenchido.
// O servidor nunca chama Emitir: o navegador do advogado envia o formulário.
type ConectorNoPortal interface {
	Conector
	// Endereco é a origem do portal (https://host), liberada na CSP.
	Endereco() string
	Formulario(c consultado.Consultado) FormularioPortal
}

// FormularioPortal descreve o POST que abre a emissão no site do tribunal.
type FormularioPortal struct {
	URL       string
	Orgao     string // sigla para o botão, ex.: "TRT2"
	Campos    []CampoPortal
	CampoNome string // o advogado confere o nome, que vai direto do navegador
}

// ConectorPorLink é implementado pelos conectores com Desafio() ==
// EmissaoNoPortal cujo site não aceita dados de fora: o advogado abre o link e
// cola o documento.
type ConectorPorLink interface {
	Conector
	Roteiro(c consultado.Consultado) RoteiroPortal
}

// DadoLido é um dado do consultado que a IA lê no documento e a tela oferece
// copiar. O valor é a chave usada no navegador, onde o dado fica: campo novo entra
// também na resposta de lerDocumento (internal/web/servidor.go) e no app.js.
type DadoLido string

const (
	LidoNome       DadoLido = "nome"
	LidoRG         DadoLido = "rg"
	LidoMae        DadoLido = "mae"
	LidoNascimento DadoLido = "nascimento"
)

// Rotulo é como o dado aparece no botão.
func (d DadoLido) Rotulo() string {
	switch d {
	case LidoRG:
		return "RG"
	case LidoMae:
		return "nome da mãe"
	default: // nome e nascimento: a chave já é o rótulo
		return string(d)
	}
}

// RoteiroPortal orienta a emissão feita à mão no site do órgão.
type RoteiroPortal struct {
	URL    string // sem dados do consultado
	Orgao  string // com artigo, para o botão: "o CJF"
	Passos []string
	Aviso  string
	// O que o site pede além do documento: a tela oferece copiar.
	PedeEmail bool       // do advogado
	Lidos     []DadoLido // do consultado, se a IA leu; os valores não passam por aqui
	RaizCNPJ  bool       // o site pede só a raiz: para empresa, copia os 8 primeiros caracteres
}

// CampoPortal é um campo já preenchido do formulário.
type CampoPortal struct{ Nome, Valor string }

// ConectorSeletivo é opcional: recusa, antes do captcha, o consultado que o
// portal não atende. O erro deve envolver ErrDadosRecusados.
type ConectorSeletivo interface {
	Aceita(c consultado.Consultado) error
}

// ConectorComObservacao é opcional: avisa o advogado do que a certidão não cobre.
type ConectorComObservacao interface {
	Observacao() string
}

// ConectorComNomeCurto é opcional: nome para listas compactas ("CNDT · TST").
type ConectorComNomeCurto interface {
	NomeCurto() string
}

// NomeCurto devolve o nome compacto do conector, ou o completo se ele não tiver.
func NomeCurto(c Conector) string {
	if n, ok := c.(ConectorComNomeCurto); ok {
		return n.NomeCurto()
	}
	return c.Nome()
}

// Observacao devolve o aviso do conector, ou vazio se ele não tiver.
func Observacao(c Conector) string {
	if o, ok := c.(ConectorComObservacao); ok {
		return o.Observacao()
	}
	return ""
}

type RepositorioAdvogados interface {
	BuscarPorID(ctx context.Context, id string) (advogado.Advogado, error)
	BuscarPorEmail(ctx context.Context, email string) (advogado.Advogado, error)
	// Criar falha com ErrConflitoDeVersao se o e-mail já tiver conta.
	Criar(ctx context.Context, a advogado.Advogado) error
	// Atualizar grava com trava otimista: falha com ErrConflitoDeVersao se a
	// versão gravada não for a.Versao (ou se a conta não existir). Em caso de
	// sucesso, a versão gravada passa a ser a.Versao+1.
	Atualizar(ctx context.Context, a advogado.Advogado) error
}

type RepositorioPedidos interface {
	Buscar(ctx context.Context, id string) (*pedido.Pedido, error)
	ListarPorAdvogado(ctx context.Context, advogadoID string, limite int) ([]*pedido.Pedido, error)
	// Salvar grava com trava otimista: falha com ErrConflitoDeVersao se a
	// versão gravada não for p.Versao, e incrementa p.Versao em caso de sucesso.
	Salvar(ctx context.Context, p *pedido.Pedido) error
}

// TokensLogin guarda apenas o hash do token do link mágico.
type TokensLogin interface {
	Guardar(ctx context.Context, hash, email string, expiraEm time.Time) error
	// Consumir apaga e devolve o token de forma atômica (uso único).
	Consumir(ctx context.Context, hash string) (email string, expiraEm time.Time, err error)
}

// Sessoes guarda apenas o hash do identificador de sessão.
type Sessoes interface {
	Criar(ctx context.Context, hash, advogadoID string, expiraEm time.Time) error
	Buscar(ctx context.Context, hash string) (advogadoID string, expiraEm time.Time, err error)
	Apagar(ctx context.Context, hash string) error
}

// ErrExtracaoIndisponivel cobre qualquer falha da IA: o advogado digita os dados.
var ErrExtracaoIndisponivel = errors.New("leitura de documento indisponível")

// Arquivo é um documento enviado pelo advogado. Só existe na memória.
type Arquivo struct {
	Tipo     string // image/jpeg, image/png, image/webp ou application/pdf
	Conteudo []byte
}

// DadosExtraidos é o palpite da IA, ainda sem validação. Campo vazio = não achou.
type DadosExtraidos struct{ Documento, Nome, RG, Mae, Nascimento string }

// ExtratorDocumentos lê quem é o titular de um documento.
type ExtratorDocumentos interface {
	Extrair(ctx context.Context, a Arquivo) (DadosExtraidos, error)
}

// LimitadorTaxa conta eventos por chave em uma janela de tempo.
type LimitadorTaxa interface {
	Permitir(ctx context.Context, chave string, limite int, janela time.Duration) (bool, error)
}

type Armazenamento interface {
	Guardar(ctx context.Context, chave string, conteudo []byte, tipo string) error
	Ler(ctx context.Context, chave string) ([]byte, error)
	Apagar(ctx context.Context, chaves ...string) error
}

// Anexo de e-mail.
type Anexo struct {
	Nome     string
	Tipo     string
	Conteudo []byte
}

// Mensagem de e-mail em texto simples (sem HTML: menos superfície e menos
// chance de cair em spam por formatação).
type Mensagem struct {
	Para    string
	Assunto string
	Texto   string
	Anexos  []Anexo
}

type Mensageiro interface {
	Enviar(ctx context.Context, m Mensagem) error
}

// FilaPedidos entrega o pedido ao trabalhador assíncrono.
type FilaPedidos interface {
	Publicar(ctx context.Context, pedidoID string) error
}

// Relogio permite testar expirações sem depender da hora real.
type Relogio func() time.Time

// GeradorID cria identificadores opacos.
type GeradorID func() string
