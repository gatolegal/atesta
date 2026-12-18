package emissao

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/advogado"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
	"github.com/gatolegal/atesta/internal/dominio/pedido"
)

// PrazoCaptcha é até quando um pedido parado em um captcha pode ser retomado.
// Precisa ser menor que o lifecycle do bucket (3 dias), que apaga as certidões
// já emitidas e ainda não enviadas.
const PrazoCaptcha = 24 * time.Hour

// ErrPedidoExpirado indica que o pedido ficou parado além de PrazoCaptcha.
var ErrPedidoExpirado = errors.New("pedido expirado; faça um novo")

// EtapaCaptcha é o captcha que o advogado vê agora: um por vez, porque a
// resposta vale cerca de 60 s e um erro não pode desfazer os anteriores.
type EtapaCaptcha struct {
	Pedido        *pedido.Pedido
	Conector      aplicacao.Conector
	Desafio       aplicacao.Desafio
	Numero, Total int
	Indisponivel  bool // o portal não devolveu o captcha
	Limitado      bool // limite de consultas atingido: captcha não foi buscado
}

// ProximoCaptcha busca o captcha do próximo conector pendente. Devolve nil
// quando não falta nenhum. Cada chamada consulta o portal e conta no limite
// (recarregar a tela também): o token vale só uns 60 s, então guardá-lo para
// reaproveitar não compensa.
func (s *Servico) ProximoCaptcha(ctx context.Context, adv advogado.Advogado, id string) (*EtapaCaptcha, error) {
	p, err := s.Buscar(ctx, adv, id)
	if err != nil {
		return nil, err
	}
	pendentes, total := s.captchas(p)
	if len(pendentes) == 0 {
		return nil, nil
	}
	if s.expirado(p) {
		return nil, ErrPedidoExpirado
	}
	conector := pendentes[0]
	etapa := &EtapaCaptcha{Pedido: p, Conector: conector, Numero: total - len(pendentes) + 1, Total: total}
	etapa.Desafio, err = s.buscarDesafio(ctx, adv, conector, p.Consultado)
	switch {
	case errors.Is(err, ErrMuitasChamadas):
		etapa.Limitado = true
	case err != nil:
		s.Log.WarnContext(ctx, "captcha indisponível", "conector", conector.Codigo(), "erro", err)
		etapa.Indisponivel = true
	}
	return etapa, nil
}

// NovoDesafio busca outro captcha de um conector pendente no pedido ("trocar imagem").
func (s *Servico) NovoDesafio(ctx context.Context, adv advogado.Advogado, id, codigo string) (aplicacao.Desafio, error) {
	p, err := s.Buscar(ctx, adv, id)
	if err != nil {
		return aplicacao.Desafio{}, err
	}
	if s.expirado(p) {
		return aplicacao.Desafio{}, aplicacao.ErrNaoEncontrado
	}
	pendentes, _ := s.captchas(p)
	for _, c := range pendentes {
		if c.Codigo() == codigo {
			return s.buscarDesafio(ctx, adv, c, p.Consultado)
		}
	}
	return aplicacao.Desafio{}, aplicacao.ErrNaoEncontrado
}

func (s *Servico) buscarDesafio(ctx context.Context, adv advogado.Advogado, c aplicacao.ConectorComDesafio, cons consultado.Consultado) (aplicacao.Desafio, error) {
	if err := s.permitir(ctx, adv, c.Codigo()); err != nil {
		return aplicacao.Desafio{}, err
	}
	return c.NovoDesafio(ctx, cons)
}

// ResponderCaptcha emite a certidão na hora e grava o resultado. Com
// ErrDesafioInvalido nada muda no pedido, e o advogado tenta outra imagem.
func (s *Servico) ResponderCaptcha(ctx context.Context, adv advogado.Advogado, id, codigo string, r aplicacao.RespostaDesafio) error {
	return s.encerrarCaptcha(ctx, adv, id, codigo, func(p *pedido.Pedido, c aplicacao.Conector) error {
		if err := s.permitir(ctx, adv, codigo); err != nil {
			return err
		}
		cert, err := c.Emitir(ctx, p.Consultado, r)
		switch {
		case errors.Is(err, aplicacao.ErrDesafioInvalido):
			s.Log.InfoContext(ctx, "captcha recusado", "pedido", p.ID, "conector", codigo, "erro", err)
			return err
		case err != nil:
			s.registrarFalha(ctx, p, codigo, err)
			return nil
		default:
			return s.guardar(ctx, p, cert)
		}
	})
}

// PularCaptcha deixa a certidão de fora deste pedido.
func (s *Servico) PularCaptcha(ctx context.Context, adv advogado.Advogado, id, codigo string) error {
	return s.encerrarCaptcha(ctx, adv, id, codigo, func(p *pedido.Pedido, _ aplicacao.Conector) error {
		s.Log.InfoContext(ctx, "emissao", "evento", "emissao", "pedido", p.ID, "conector", codigo, "situacao", pedido.Pulada)
		return p.RegistrarPulada(codigo)
	})
}

// encerrarCaptcha aplica a ação ao conector pendente e grava. Repetir a ação
// (clique duplo, voltar) não refaz a emissão: só garante a ida para a fila,
// caso a publicação anterior tenha falhado.
func (s *Servico) encerrarCaptcha(ctx context.Context, adv advogado.Advogado, id, codigo string, acao func(*pedido.Pedido, aplicacao.Conector) error) error {
	p, err := s.Buscar(ctx, adv, id)
	if err != nil {
		return err
	}
	pendentes, _ := s.captchas(p)
	i := slices.IndexFunc(pendentes, func(c aplicacao.ConectorComDesafio) bool { return c.Codigo() == codigo })
	if i < 0 {
		return s.repetirCaptcha(ctx, p, codigo, len(pendentes))
	}
	if s.expirado(p) {
		return ErrPedidoExpirado
	}
	if err := acao(p, pendentes[i]); err != nil {
		return err
	}
	return s.salvarEPublicar(ctx, p)
}

func (s *Servico) repetirCaptcha(ctx context.Context, p *pedido.Pedido, codigo string, pendentes int) error {
	if _, ok := s.comDesafio(codigo); !ok || !slices.ContainsFunc(p.Emissoes, func(e pedido.Emissao) bool { return e.Conector == codigo }) {
		return aplicacao.ErrNaoEncontrado
	}
	if pendentes > 0 || p.EnviadoEm != nil {
		return nil
	}
	if s.expirado(p) {
		return ErrPedidoExpirado
	}
	return s.publicar(ctx, p)
}

// AguardaCaptcha diz se o pedido ainda depende do advogado.
func (s *Servico) AguardaCaptcha(p *pedido.Pedido) bool {
	pendentes, _ := s.captchas(p)
	return len(pendentes) > 0
}

// Expirado diz se o pedido parou em um captcha e não pode mais ser retomado.
func (s *Servico) Expirado(p *pedido.Pedido) bool { return s.AguardaCaptcha(p) && s.expirado(p) }

func (s *Servico) expirado(p *pedido.Pedido) bool {
	return s.Agora().Sub(p.CriadoEm) > PrazoCaptcha
}

// captchas lista os conectores do pedido que ainda esperam captcha e o total
// de conectores com captcha.
func (s *Servico) captchas(p *pedido.Pedido) (pendentes []aplicacao.ConectorComDesafio, total int) {
	for _, e := range p.Emissoes {
		c, ok := s.comDesafio(e.Conector)
		if !ok || recusado(c, p) {
			continue
		}
		total++
		if e.Situacao == pedido.Pendente {
			pendentes = append(pendentes, c)
		}
	}
	return pendentes, total
}

// recusado diz se o conector nem chegou a pedir captcha neste pedido.
func recusado(c aplicacao.Conector, p *pedido.Pedido) bool {
	seletivo, ok := c.(aplicacao.ConectorSeletivo)
	return ok && seletivo.Aceita(p.Consultado) != nil
}

func (s *Servico) comDesafio(codigo string) (aplicacao.ConectorComDesafio, bool) {
	c, ok := s.Catalogo.Buscar(codigo)
	if !ok || c.Desafio() != aplicacao.DesafioCaptcha {
		return nil, false
	}
	cd, ok := c.(aplicacao.ConectorComDesafio)
	return cd, ok
}

// salvarEPublicar grava o pedido e, se não falta captcha, manda para a fila.
func (s *Servico) salvarEPublicar(ctx context.Context, p *pedido.Pedido) error {
	if err := s.Pedidos.Salvar(ctx, p); err != nil {
		return fmt.Errorf("salvar pedido: %w", err)
	}
	if s.AguardaCaptcha(p) {
		return nil
	}
	return s.publicar(ctx, p)
}

func (s *Servico) publicar(ctx context.Context, p *pedido.Pedido) error {
	if err := s.Fila.Publicar(ctx, p.ID); err != nil {
		return fmt.Errorf("publicar pedido: %w", err)
	}
	return nil
}
