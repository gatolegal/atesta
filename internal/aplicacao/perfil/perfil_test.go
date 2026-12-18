package perfil_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/aplicacao/perfil"
	"github.com/gatolegal/atesta/internal/aplicacao/testes"
	"github.com/gatolegal/atesta/internal/dominio/advogado"
	"github.com/gatolegal/atesta/internal/infra/memoria"
)

// Risco: código de conector forjado no formulário ser gravado no perfil.
func TestConfigurarConectores(t *testing.T) {
	ctx := context.Background()
	banco := memoria.NovoBanco(time.Now)
	adv, _ := advogado.Novo("adv1", "ana@adv.br", nil, time.Now())
	_ = banco.Criar(ctx, adv)
	s := &perfil.Servico{Advogados: banco, Catalogo: aplicacao.NovoCatalogo(&testes.ConectorFalso{Cod: "tst"})}

	if _, err := s.ConfigurarConectores(ctx, adv, []string{"tst", "../../etc"}); !errors.Is(err, perfil.ErrConectorInexistente) {
		t.Errorf("erro = %v; esperado ErrConectorInexistente", err)
	}
	if _, err := s.ConfigurarConectores(ctx, adv, []string{"tst"}); err != nil {
		t.Fatal(err)
	}
	gravado, _ := banco.BuscarPorID(ctx, "adv1")
	if len(gravado.ConectoresAtivos) != 1 {
		t.Errorf("ConectoresAtivos = %v", gravado.ConectoresAtivos)
	}
}

// Risco: cadastro duplicado, ou conta emitindo em portal que o advogado não
// escolheu (a conta nasce sem conectores; o guia de primeiro acesso ativa).
func TestCadastrar(t *testing.T) {
	ctx := context.Background()
	banco := memoria.NovoBanco(time.Now)
	s := &perfil.Servico{Advogados: banco, Catalogo: aplicacao.NovoCatalogo(&testes.ConectorFalso{Cod: "tst"}), Agora: time.Now, NovoID: aplicacao.NovoID}

	adv, err := s.Cadastrar(ctx, "Ana@Adv.br")
	if err != nil || adv.Email != "ana@adv.br" || len(adv.ConectoresAtivos) != 0 {
		t.Fatalf("Cadastrar = %+v, %v", adv, err)
	}
	if _, err := s.Cadastrar(ctx, "ana@adv.br"); !errors.Is(err, perfil.ErrJaCadastrado) {
		t.Errorf("segundo cadastro: erro = %v; esperado ErrJaCadastrado", err)
	}
	if _, err := s.Cadastrar(ctx, "não é e-mail"); !errors.Is(err, advogado.ErrEmailInvalido) {
		t.Errorf("e-mail inválido: erro = %v", err)
	}
}

// Risco: avisar de conector que o advogado já conhece, ou nunca avisar.
func TestNovidades(t *testing.T) {
	ctx := context.Background()
	banco := memoria.NovoBanco(time.Now)
	tst, trt := &testes.ConectorFalso{Cod: "tst"}, &testes.ConectorFalso{Cod: "trt"}
	s := &perfil.Servico{Advogados: banco, Catalogo: aplicacao.NovoCatalogo(tst, trt), Agora: time.Now, NovoID: aplicacao.NovoID}
	novidades := func(id string) string {
		adv, err := banco.BuscarPorID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		var codigos []string
		for _, c := range s.Novidades(adv) {
			codigos = append(codigos, c.Codigo())
		}
		return strings.Join(codigos, ",")
	}

	nova, _ := s.Cadastrar(ctx, "nova@adv.br")
	if n := novidades(nova.ID); n != "" {
		t.Errorf("primeiro acesso: %q; o guia já apresenta todos", n)
	}
	if _, err := s.ConfigurarConectores(ctx, nova, []string{"tst"}); err != nil {
		t.Fatal(err)
	}
	if n := novidades(nova.ID); n != "" {
		t.Errorf("viu os dois e escolheu um: %q não é novidade", n)
	}

	antiga, _ := advogado.Novo("antiga", "antiga@adv.br", []string{"tst"}, time.Now()) // de antes da lista de vistos
	_ = banco.Criar(ctx, antiga)
	if n := novidades("antiga"); n != "trt" {
		t.Errorf("conta antiga: %q; esperado trt", n)
	}
	if err := s.DispensarNovidades(ctx, antiga, []string{"trt", "forjado"}); err != nil {
		t.Fatal(err)
	}
	gravado, _ := banco.BuscarPorID(ctx, "antiga")
	if n := novidades("antiga"); n != "" || len(gravado.ConectoresVistos) != 1 || len(gravado.ConectoresAtivos) != 1 {
		t.Errorf("depois de dispensar: novidades %q, conta %+v", n, gravado)
	}

	s.Catalogo = aplicacao.NovoCatalogo(tst, trt, &testes.ConectorFalso{Cod: "cjf"})
	if n := novidades("antiga"); n != "cjf" {
		t.Errorf("conector seguinte: %q; esperado cjf", n)
	}
}

// Risco: duas abas abertas, e a segunda gravação desfazer a escolha da primeira.
func TestGravacoesSimultaneas_NaoSeDesfazem(t *testing.T) {
	ctx := context.Background()
	banco := memoria.NovoBanco(time.Now)
	s := &perfil.Servico{Advogados: banco, Catalogo: aplicacao.NovoCatalogo(&testes.ConectorFalso{Cod: "tst"}, &testes.ConectorFalso{Cod: "trt"})}
	lida, _ := advogado.Novo("adv1", "ana@adv.br", []string{"tst"}, time.Now())
	_ = banco.Criar(ctx, lida)

	if _, err := s.ConfigurarConectores(ctx, lida, []string{"tst", "trt"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DispensarNovidades(ctx, lida, []string{"trt"}); err != nil { // aba com a conta antiga
		t.Fatal(err)
	}
	if a, _ := banco.BuscarPorID(ctx, "adv1"); len(a.ConectoresAtivos) != 2 {
		t.Errorf("seleção desfeita pela outra aba: %v", a.ConectoresAtivos)
	}
}
