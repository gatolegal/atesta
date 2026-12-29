// Package testes tem dublês das portas, usados só pelos testes.
package testes

import (
	"context"
	"sync"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
)

// ConectorFalso devolve, em ordem, os erros de Erros e depois sucesso.
type ConectorFalso struct {
	Cod        string
	ComDesafio bool
	Erros      []error
	Conteudo   []byte
	// ErroDesafio simula o portal fora do ar ao buscar o captcha.
	ErroDesafio error
	Recusa      error  // devolvido por Aceita
	Aviso       string // devolvido por Observacao

	mu        sync.Mutex
	chamadas  int
	respostas []aplicacao.RespostaDesafio
}

func (c *ConectorFalso) Codigo() string { return c.Cod }
func (c *ConectorFalso) Nome() string   { return "Portal " + c.Cod }

func (c *ConectorFalso) Aceita(consultado.Consultado) error { return c.Recusa }
func (c *ConectorFalso) Observacao() string                 { return c.Aviso }

func (c *ConectorFalso) Desafio() aplicacao.TipoDesafio {
	if c.ComDesafio {
		return aplicacao.DesafioCaptcha
	}
	return aplicacao.SemDesafio
}

func (c *ConectorFalso) NovoDesafio(context.Context, consultado.Consultado) (aplicacao.Desafio, error) {
	if c.ErroDesafio != nil {
		return aplicacao.Desafio{}, c.ErroDesafio
	}
	return aplicacao.Desafio{Token: "tok-" + c.Cod, Imagem: []byte("img"), TipoImagem: "image/jpeg", CodigoPorta: c.Cod, Caracteres: 6}, nil
}

func (c *ConectorFalso) Emitir(_ context.Context, _ consultado.Consultado, r aplicacao.RespostaDesafio) (certidao.Certidao, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.chamadas++
	c.respostas = append(c.respostas, r)
	if c.chamadas <= len(c.Erros) && c.Erros[c.chamadas-1] != nil {
		return certidao.Certidao{}, c.Erros[c.chamadas-1]
	}
	conteudo := c.Conteudo
	if conteudo == nil {
		conteudo = []byte("%PDF-1.4 certidao " + c.Cod)
	}
	return certidao.Certidao{Conector: c.Cod, NomeArquivo: c.Cod + ".pdf", Conteudo: conteudo, EmitidaEm: time.Now()}, nil
}

// ConectorNoPortal é um portal em que o próprio advogado emite.
type ConectorNoPortal struct{ ConectorFalso }

func (c *ConectorNoPortal) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *ConectorNoPortal) Endereco() string               { return "https://tribunal.exemplo" }
func (c *ConectorNoPortal) Formulario(cons consultado.Consultado) aplicacao.FormularioPortal {
	return aplicacao.FormularioPortal{
		URL: "https://tribunal.exemplo/emitir", Orgao: "Tribunal", CampoNome: "nome",
		Campos: []aplicacao.CampoPortal{{Nome: "doc", Valor: cons.Documento.Formatado()}},
	}
}

// ConectorPorLink é um portal em que o advogado emite colando o documento.
type ConectorPorLink struct {
	ConectorFalso
	PedeEmail, PedeNome, PedeNascimento, RaizCNPJ bool
}

func (c *ConectorPorLink) Desafio() aplicacao.TipoDesafio { return aplicacao.EmissaoNoPortal }
func (c *ConectorPorLink) Roteiro(consultado.Consultado) aplicacao.RoteiroPortal {
	return aplicacao.RoteiroPortal{URL: "https://colar.exemplo/#/pedir", Orgao: "o Órgão", Passos: []string{"Passo único."}, Aviso: "Aviso do órgão.",
		PedeEmail: c.PedeEmail, PedeNome: c.PedeNome, PedeNascimento: c.PedeNascimento, RaizCNPJ: c.RaizCNPJ}
}

// Chamadas informa quantas vezes Emitir foi chamado.
func (c *ConectorFalso) Chamadas() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.chamadas
}

// Respostas devolve as respostas de desafio recebidas.
func (c *ConectorFalso) Respostas() []aplicacao.RespostaDesafio {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]aplicacao.RespostaDesafio(nil), c.respostas...)
}
