package emissao_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/aplicacao/testes"
	"github.com/gatolegal/atesta/internal/dominio/pedido"
)

// Risco: a emissão no site do tribunal atrasar as outras, virar um captcha que
// não existe, ou o advogado achar que o e-mail já traz todas as certidões.
func TestEmissaoNoPortal_NaoSeguraAsOutrasEOEmailAvisa(t *testing.T) {
	fisico := &testes.ConectorNoPortal{ConectorFalso: testes.ConectorFalso{Cod: "fisico"}}
	a := novoAmbiente(t, fisico, &testes.ConectorFalso{Cod: "trt"}, &testes.ConectorFalso{Cod: "tst", ComDesafio: true})
	a.servico.URLBase = "https://atesta.exemplo"

	id := a.solicitarEProcessar(t, map[string]aplicacao.RespostaDesafio{"tst": {Token: "tok", Resposta: "rb8b7v"}})

	if fisico.Chamadas() != 0 {
		t.Error("o servidor chamou um portal que só aceita o navegador do advogado")
	}
	msgs := a.caixa.Todas()
	if len(msgs) != 1 || len(msgs[0].Anexos) != 2 {
		t.Fatalf("e-mails = %d; esperado 1 com as 2 outras certidões", len(msgs))
	}
	m := msgs[0]
	if !strings.Contains(m.Texto, "[NO PORTAL] Portal fisico") || !strings.Contains(m.Texto, "https://atesta.exemplo/pedidos/"+id) {
		t.Errorf("e-mail não diz onde emitir a que falta:\n%s", m.Texto)
	}
	if !strings.Contains(m.Assunto, "2 emitida(s), 1 no site do tribunal") || strings.Contains(m.Assunto, "falha") {
		t.Errorf("assunto = %q", m.Assunto)
	}
}

// Risco: com só esse conector, o pedido ficar preso ou o e-mail dizer que há anexos.
func TestSoEmissaoNoPortal_EmailSemPrometerAnexo(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorNoPortal{ConectorFalso: testes.ConectorFalso{Cod: "fisico"}})
	p := a.solicitar(t)
	if a.servico.AguardaCaptcha(p) || p.Emissoes[0].Situacao != pedido.NoPortal {
		t.Fatalf("situação = %q; esperado %q, sem captcha", p.Emissoes[0].Situacao, pedido.NoPortal)
	}
	if err := a.servico.Processar(context.Background(), p.ID); err != nil {
		t.Fatal(err)
	}
	msgs := a.caixa.Todas()
	if len(msgs) != 1 || strings.Contains(msgs[0].Texto, "anexad") {
		t.Fatalf("e-mails = %+v; esperado 1 sem prometer anexos", msgs)
	}
}

// Risco: um consultado que o portal não atende ser mandado para lá mesmo assim.
func TestEmissaoNoPortal_RecusadoContinuaRecusado(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorNoPortal{ConectorFalso: testes.ConectorFalso{Cod: "fisico", Recusa: aplicacao.ErrDadosRecusados}})
	if p := a.solicitar(t); p.Emissoes[0].Situacao != pedido.Falhou {
		t.Errorf("situação = %q; esperado falhou", p.Emissoes[0].Situacao)
	}
}
