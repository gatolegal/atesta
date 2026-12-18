// Package perfil cuida das preferências do advogado (conectores ativos).
package perfil

import (
	"context"
	"errors"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/advogado"
)

var (
	ErrConectorInexistente = errors.New("conector inexistente")
	ErrJaCadastrado        = errors.New("e-mail já cadastrado")
)

// Servico cadastra e configura o perfil do advogado.
type Servico struct {
	Advogados aplicacao.RepositorioAdvogados
	Catalogo  *aplicacao.Catalogo
	Agora     aplicacao.Relogio
	NovoID    aplicacao.GeradorID
}

// Cadastrar cria a conta (cadastro fechado: só o administrador chama, via
// cmd/cadastrar). A conta nasce sem conectores: no primeiro acesso, o guia
// leva o advogado a escolher os portais (cada um tem exigências próprias).
func (s *Servico) Cadastrar(ctx context.Context, email string) (advogado.Advogado, error) {
	adv, err := advogado.Novo(s.NovoID(), email, nil, s.Agora())
	if err != nil {
		return advogado.Advogado{}, err
	}
	err = s.Advogados.Criar(ctx, adv)
	if errors.Is(err, aplicacao.ErrConflitoDeVersao) {
		return advogado.Advogado{}, ErrJaCadastrado
	}
	return adv, err
}

// ConfigurarConectores grava a seleção, recusando códigos fora do catálogo.
func (s *Servico) ConfigurarConectores(ctx context.Context, adv advogado.Advogado, codigos []string) (advogado.Advogado, error) {
	for _, codigo := range codigos {
		if _, ok := s.Catalogo.Buscar(codigo); !ok {
			return adv, ErrConectorInexistente
		}
	}
	return s.alterar(ctx, adv, func(a *advogado.Advogado) {
		a.DefinirConectores(codigos)
		a.MarcarVistos(s.Catalogo.Codigos()) // a tela mostra todos
	})
}

// alterar aplica a mudança e grava. Se outra aba gravou antes, relê a conta e
// reaplica só esta mudança, sem desfazer a outra.
func (s *Servico) alterar(ctx context.Context, adv advogado.Advogado, mudar func(*advogado.Advogado)) (advogado.Advogado, error) {
	for tentativa := 0; ; tentativa++ {
		mudar(&adv)
		err := s.Advogados.Atualizar(ctx, adv)
		if err == nil {
			adv.Versao++
			return adv, nil
		}
		if !errors.Is(err, aplicacao.ErrConflitoDeVersao) || tentativa == 2 {
			return adv, err
		}
		if adv, err = s.Advogados.BuscarPorID(ctx, adv.ID); err != nil {
			return adv, err
		}
	}
}

// Novidades lista os conectores que o advogado ainda não conhece. Sem nenhum
// conector ativo não há novidade: o guia já apresenta todos.
func (s *Servico) Novidades(adv advogado.Advogado) []aplicacao.Conector {
	if len(s.Catalogo.Ativos(adv.ConectoresAtivos)) == 0 {
		return nil
	}
	var novos []aplicacao.Conector
	for _, c := range s.Catalogo.Listar() {
		if !adv.Conhece(c.Codigo()) {
			novos = append(novos, c)
		}
	}
	return novos
}

// DispensarNovidades encerra o aviso dos conectores apresentados. Código fora
// do catálogo é ignorado.
func (s *Servico) DispensarNovidades(ctx context.Context, adv advogado.Advogado, codigos []string) error {
	var vistos []string
	for _, codigo := range codigos {
		if _, ok := s.Catalogo.Buscar(codigo); ok {
			vistos = append(vistos, codigo)
		}
	}
	if len(vistos) == 0 {
		return nil
	}
	_, err := s.alterar(ctx, adv, func(a *advogado.Advogado) { a.MarcarVistos(vistos) })
	return err
}
