package emissao_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/aplicacao/emissao"
	"github.com/gatolegal/atesta/internal/aplicacao/testes"
	"github.com/gatolegal/atesta/internal/dominio/advogado"
	"github.com/gatolegal/atesta/internal/dominio/documento"
	"github.com/gatolegal/atesta/internal/dominio/pedido"
	"github.com/gatolegal/atesta/internal/infra/memoria"
)

const cpf = "529.982.247-25"

type ambiente struct {
	servico *emissao.Servico
	banco   *memoria.Banco
	caixa   *memoria.Caixa
	fila    *memoria.Fila
	adv     advogado.Advogado
}

func novoAmbiente(t *testing.T, conectores ...aplicacao.Conector) *ambiente {
	t.Helper()
	agora := func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) }
	banco := memoria.NovoBanco(agora)
	cat := aplicacao.NovoCatalogo(conectores...)
	adv, err := advogado.Novo("adv1", "ana@adv.br", cat.Codigos(), agora())
	if err != nil {
		t.Fatal(err)
	}
	if err := banco.Criar(context.Background(), adv); err != nil {
		t.Fatal(err)
	}
	a := &ambiente{banco: banco, caixa: &memoria.Caixa{}, fila: &memoria.Fila{}, adv: adv}
	a.servico = &emissao.Servico{
		Catalogo:      cat,
		Pedidos:       banco.Pedidos(),
		Advogados:     banco,
		Armazenamento: banco.Arquivos(),
		Fila:          a.fila,
		Mensageiro:    a.caixa,
		Limitador:     banco,
		Agora:         agora,
		NovoID:        aplicacao.NovoID,
		Log:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		Tentativas:    3,
		Espera:        time.Millisecond,
	}
	return a
}

// solicitarEProcessar segue o caminho do advogado: cria o pedido, responde ou
// pula cada captcha (sem resposta = pular) e deixa o trabalhador terminar.
func (a *ambiente) solicitarEProcessar(t *testing.T, respostas map[string]aplicacao.RespostaDesafio) string {
	t.Helper()
	ctx := context.Background()
	p := a.solicitar(t)
	for {
		etapa, err := a.servico.ProximoCaptcha(ctx, a.adv, p.ID)
		if err != nil {
			t.Fatalf("ProximoCaptcha: %v", err)
		}
		if etapa == nil {
			break
		}
		if r, ok := respostas[etapa.Conector.Codigo()]; ok {
			err = a.servico.ResponderCaptcha(ctx, a.adv, p.ID, etapa.Conector.Codigo(), r)
		} else {
			err = a.servico.PularCaptcha(ctx, a.adv, p.ID, etapa.Conector.Codigo())
		}
		if err != nil {
			t.Fatalf("captcha de %s: %v", etapa.Conector.Codigo(), err)
		}
	}
	if err := a.servico.Processar(ctx, p.ID); err != nil {
		t.Fatalf("Processar: %v", err)
	}
	return p.ID
}

func (a *ambiente) solicitar(t *testing.T) *pedido.Pedido {
	t.Helper()
	p, err := a.servico.Solicitar(context.Background(), a.adv, cpf)
	if err != nil {
		t.Fatalf("Solicitar: %v", err)
	}
	return p
}

func TestFluxoFeliz_UmEmailComTodasAsCertidoesEArquivosApagados(t *testing.T) {
	tst := &testes.ConectorFalso{Cod: "tst", ComDesafio: true}
	trt := &testes.ConectorFalso{Cod: "trt"}
	a := novoAmbiente(t, tst, trt)

	a.solicitarEProcessar(t, map[string]aplicacao.RespostaDesafio{"tst": {Token: "tok", Resposta: "rb8b7v"}})

	msgs := a.caixa.Todas()
	if len(msgs) != 1 {
		t.Fatalf("e-mails = %d; esperado 1 consolidado", len(msgs))
	}
	m := msgs[0]
	if m.Para != "ana@adv.br" || len(m.Anexos) != 2 {
		t.Errorf("e-mail para %q com %d anexos; esperado ana@adv.br com 2", m.Para, len(m.Anexos))
	}
	if strings.Contains(m.Assunto, "52998224725") || strings.Contains(m.Assunto, cpf) {
		t.Errorf("assunto expõe o CPF completo: %q", m.Assunto)
	}
	if r := tst.Respostas(); len(r) != 1 || r[0].Resposta != "rb8b7v" {
		t.Errorf("captcha não chegou ao conector: %+v", r)
	}
	if n := a.banco.QuantidadeArquivos(); n != 0 {
		t.Errorf("restaram %d arquivos depois do envio (LGPD: devem ser apagados)", n)
	}
}

// Risco: com vários portais, um captcha errado obrigar a refazer os que já
// deram certo, ou o e-mail sair antes de todos serem respondidos.
func TestCaptchaErrado_SoEleERefeitoEAFilaEspera(t *testing.T) {
	a1 := &testes.ConectorFalso{Cod: "a", ComDesafio: true}
	b := &testes.ConectorFalso{Cod: "b", ComDesafio: true, Erros: []error{aplicacao.ErrDesafioInvalido}}
	a := novoAmbiente(t, a1, b, &testes.ConectorFalso{Cod: "c"})
	ctx, r := context.Background(), aplicacao.RespostaDesafio{Token: "tok", Resposta: "abc123"}
	p := a.solicitar(t)

	if err := a.servico.ResponderCaptcha(ctx, a.adv, p.ID, "a", r); err != nil {
		t.Fatal(err)
	}
	if err := a.servico.ResponderCaptcha(ctx, a.adv, p.ID, "b", r); !errors.Is(err, aplicacao.ErrDesafioInvalido) {
		t.Fatalf("erro = %v; esperado ErrDesafioInvalido", err)
	}
	if len(a.fila.Publicados) != 0 {
		t.Error("pedido foi para a fila com captcha pendente")
	}
	etapa, err := a.servico.ProximoCaptcha(ctx, a.adv, p.ID)
	if err != nil || etapa == nil || etapa.Conector.Codigo() != "b" || etapa.Numero != 2 || etapa.Total != 2 {
		t.Fatalf("próxima etapa = %+v, %v; esperado b, 2 de 2", etapa, err)
	}
	if err := a.servico.ResponderCaptcha(ctx, a.adv, p.ID, "b", r); err != nil {
		t.Fatal(err)
	}
	if a1.Chamadas() != 1 {
		t.Errorf("portal a chamado %d vezes; o erro em b não pode refazer a", a1.Chamadas())
	}
	if len(a.fila.Publicados) != 1 {
		t.Fatalf("publicações = %d; esperado 1, depois do último captcha", len(a.fila.Publicados))
	}
	if err := a.servico.Processar(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if n := len(a.caixa.Todas()[0].Anexos); n != 3 {
		t.Errorf("anexos = %d; esperado 3", n)
	}
}

// Risco: reenviar a tela (clique duplo, voltar) emitir duas vezes ou falhar.
// Também cobre a fila fora do ar: reenviar publica o pedido que ficou parado.
func TestCaptchaJaRespondido_NaoEmiteDeNovoEReenviaParaAFila(t *testing.T) {
	tst := &testes.ConectorFalso{Cod: "tst", ComDesafio: true}
	a := novoAmbiente(t, tst)
	ctx, r := context.Background(), aplicacao.RespostaDesafio{Token: "tok", Resposta: "abc123"}
	p := a.solicitar(t)
	for range 2 {
		if err := a.servico.ResponderCaptcha(ctx, a.adv, p.ID, "tst", r); err != nil {
			t.Fatal(err)
		}
	}
	if tst.Chamadas() != 1 || len(a.fila.Publicados) != 2 {
		t.Errorf("emissões = %d, publicações = %d; esperado 1 e 2", tst.Chamadas(), len(a.fila.Publicados))
	}
	if err := a.servico.Processar(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.servico.ResponderCaptcha(ctx, a.adv, p.ID, "tst", r); err != nil || len(a.fila.Publicados) != 2 {
		t.Errorf("pedido já enviado voltou para a fila: %v, %d publicações", err, len(a.fila.Publicados))
	}
}

// Risco: IDOR. Outro advogado gastar captchas ou mexer no pedido alheio.
func TestCaptcha_SoODonoDoPedido(t *testing.T) {
	tst := &testes.ConectorFalso{Cod: "tst", ComDesafio: true}
	a := novoAmbiente(t, tst)
	ctx, outro := context.Background(), advogado.Advogado{ID: "adv2", ConectoresAtivos: []string{"tst"}}
	p := a.solicitar(t)
	_, errProximo := a.servico.ProximoCaptcha(ctx, outro, p.ID)
	errResponder := a.servico.ResponderCaptcha(ctx, outro, p.ID, "tst", aplicacao.RespostaDesafio{Token: "t", Resposta: "r"})
	errPular := a.servico.PularCaptcha(ctx, outro, p.ID, "tst")
	for nome, err := range map[string]error{"próximo": errProximo, "responder": errResponder, "pular": errPular} {
		if !errors.Is(err, aplicacao.ErrNaoEncontrado) {
			t.Errorf("%s: erro = %v; esperado ErrNaoEncontrado", nome, err)
		}
	}
	if tst.Chamadas() != 0 {
		t.Error("portal foi chamado por quem não é dono do pedido")
	}
}

// Risco: forjar o código para encerrar um conector sem captcha ou fora do pedido.
func TestCaptcha_CodigoForaDaFila(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "tst", ComDesafio: true}, &testes.ConectorFalso{Cod: "trt"})
	p := a.solicitar(t)
	for _, codigo := range []string{"trt", "inexistente"} {
		if err := a.servico.PularCaptcha(context.Background(), a.adv, p.ID, codigo); !errors.Is(err, aplicacao.ErrNaoEncontrado) {
			t.Errorf("pular %q: erro = %v; esperado ErrNaoEncontrado", codigo, err)
		}
	}
}

// Risco: reenviar um pedido antigo, já respondido, depois que o bucket apagou
// os PDFs: o trabalhador falharia até a fila de erros.
func TestPedidoRespondidoENaoEnviado_NaoVoltaParaAFilaDepoisDoPrazo(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "tst", ComDesafio: true})
	ctx, r := context.Background(), aplicacao.RespostaDesafio{Token: "tok", Resposta: "abc123"}
	p := a.solicitar(t)
	if err := a.servico.ResponderCaptcha(ctx, a.adv, p.ID, "tst", r); err != nil {
		t.Fatal(err)
	}
	a.servico.Agora = func() time.Time { return p.CriadoEm.Add(emissao.PrazoCaptcha + time.Second) }
	if err := a.servico.ResponderCaptcha(ctx, a.adv, p.ID, "tst", r); !errors.Is(err, emissao.ErrPedidoExpirado) {
		t.Errorf("erro = %v; esperado ErrPedidoExpirado", err)
	}
	if len(a.fila.Publicados) != 1 {
		t.Errorf("publicações = %d; esperado 1", len(a.fila.Publicados))
	}
}

// Risco: retomar um pedido abandonado cujos arquivos o bucket já apagou
// (lifecycle de 3 dias), o que travaria o envio.
func TestPedidoAbandonado_NaoPodeSerRetomadoDepoisDoPrazo(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "tst", ComDesafio: true})
	p := a.solicitar(t)
	if !a.servico.AguardaCaptcha(p) {
		t.Fatal("pedido novo deveria aguardar captcha")
	}
	a.servico.Agora = func() time.Time { return p.CriadoEm.Add(emissao.PrazoCaptcha + time.Second) }
	if _, err := a.servico.ProximoCaptcha(context.Background(), a.adv, p.ID); !errors.Is(err, emissao.ErrPedidoExpirado) {
		t.Errorf("erro = %v; esperado ErrPedidoExpirado", err)
	}
	if err := a.servico.PularCaptcha(context.Background(), a.adv, p.ID, "tst"); !errors.Is(err, emissao.ErrPedidoExpirado) {
		t.Errorf("pular: erro = %v; esperado ErrPedidoExpirado", err)
	}
}

func TestDocumentoInvalido(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "trt"})
	_, err := a.servico.Solicitar(context.Background(), a.adv, "123")
	if !errors.Is(err, documento.ErrInvalido) {
		t.Errorf("erro = %v; esperado documento.ErrInvalido", err)
	}
}

// Risco: uma falha num portal impedir a entrega das certidões dos outros.
func TestFalhaParcial_EmailSaiEListaAFalha(t *testing.T) {
	recusa := fmt.Errorf("%w: O CNPJ / CPF informado é inválido.", aplicacao.ErrDadosRecusados)
	a := novoAmbiente(t,
		&testes.ConectorFalso{Cod: "ok"},
		&testes.ConectorFalso{Cod: "recusa", Erros: []error{recusa}},
		&testes.ConectorFalso{Cod: "bug", Erros: []error{errors.New("nil pointer em tst.go:42")}},
	)
	a.solicitarEProcessar(t, nil)

	m := a.caixa.Todas()[0]
	if len(m.Anexos) != 1 {
		t.Errorf("anexos = %d; esperado 1", len(m.Anexos))
	}
	if !strings.Contains(m.Texto, "O CNPJ / CPF informado é inválido.") {
		t.Error("e-mail deve trazer o motivo dado pelo portal")
	}
	if strings.Contains(m.Texto, "tst.go:42") {
		t.Error("e-mail não pode expor detalhes internos de erros inesperados")
	}
	if !strings.Contains(m.Assunto, "2 falha(s)") {
		t.Errorf("assunto deve resumir as falhas: %q", m.Assunto)
	}
}

func TestPortalInstavel_TentaDeNovo(t *testing.T) {
	instavel := &testes.ConectorFalso{Cod: "trt", Erros: []error{aplicacao.ErrPortalIndisponivel, aplicacao.ErrPortalIndisponivel}}
	a := novoAmbiente(t, instavel)
	a.solicitarEProcessar(t, nil)

	if instavel.Chamadas() != 3 {
		t.Errorf("chamadas = %d; esperado 3 (2 falhas + sucesso)", instavel.Chamadas())
	}
	if len(a.caixa.Todas()[0].Anexos) != 1 {
		t.Error("certidão emitida na 3ª tentativa deveria estar anexada")
	}
}

func TestPortalForaDoAr_DesisteDepoisDasTentativas(t *testing.T) {
	fora := &testes.ConectorFalso{Cod: "trt", Erros: []error{aplicacao.ErrPortalIndisponivel, aplicacao.ErrPortalIndisponivel, aplicacao.ErrPortalIndisponivel}}
	a := novoAmbiente(t, fora)
	a.solicitarEProcessar(t, nil)

	if fora.Chamadas() != 3 {
		t.Errorf("chamadas = %d; esperado 3", fora.Chamadas())
	}
	if !strings.Contains(a.caixa.Todas()[0].Texto, "indisponível") {
		t.Error("e-mail deveria explicar que o portal estava indisponível")
	}
}

// Risco: o SQS entrega a mesma mensagem duas vezes.
func TestProcessar_Idempotente(t *testing.T) {
	trt := &testes.ConectorFalso{Cod: "trt"}
	a := novoAmbiente(t, trt)
	id := a.solicitarEProcessar(t, nil)

	if err := a.servico.Processar(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if len(a.caixa.Todas()) != 1 || trt.Chamadas() != 1 {
		t.Errorf("reprocessar gerou %d e-mails e %d emissões; esperado 1 e 1", len(a.caixa.Todas()), trt.Chamadas())
	}
}

// Risco: falha no envio perder as certidões já emitidas.
func TestFalhaNoEnvio_MantemArquivosParaNovaTentativa(t *testing.T) {
	trt := &testes.ConectorFalso{Cod: "trt"}
	a := novoAmbiente(t, trt)
	a.caixa.Falha = errors.New("SES fora do ar")
	ctx := context.Background()

	p := a.solicitar(t)
	if err := a.servico.Processar(ctx, p.ID); err == nil {
		t.Fatal("Processar deveria devolver erro para a fila tentar de novo")
	}
	if a.banco.QuantidadeArquivos() != 1 {
		t.Fatal("certidão deve continuar guardada até o envio dar certo")
	}

	a.caixa.Falha = nil
	if err := a.servico.Processar(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if len(a.caixa.Todas()) != 1 || trt.Chamadas() != 1 {
		t.Errorf("nova tentativa: %d e-mails, %d emissões; esperado 1 e 1 (sem reemitir)", len(a.caixa.Todas()), trt.Chamadas())
	}
}

// Risco: anexos acima do limite do SES fazerem o e-mail inteiro ser recusado.
func TestAnexosGrandes_DivididosEmVariosEmails(t *testing.T) {
	grande := make([]byte, emissao.LimiteAnexosPorEmail/2+1)
	a := novoAmbiente(t,
		&testes.ConectorFalso{Cod: "a", Conteudo: grande},
		&testes.ConectorFalso{Cod: "b", Conteudo: grande},
		&testes.ConectorFalso{Cod: "c", Conteudo: []byte("%PDF pequeno")},
	)
	a.solicitarEProcessar(t, nil)

	msgs := a.caixa.Todas()
	total := 0
	for _, m := range msgs {
		tamanho := 0
		for _, anexo := range m.Anexos {
			tamanho += len(anexo.Conteudo)
		}
		if tamanho > emissao.LimiteAnexosPorEmail {
			t.Errorf("e-mail com %d bytes de anexos passa do limite", tamanho)
		}
		total += len(m.Anexos)
	}
	if len(msgs) != 2 || total != 3 {
		t.Errorf("e-mails = %d, anexos = %d; esperado 2 e 3", len(msgs), total)
	}
	if !strings.Contains(msgs[0].Assunto, "parte 1 de 2") {
		t.Errorf("assunto deveria indicar a parte: %q", msgs[0].Assunto)
	}
}

// Risco: IDOR. Pedido (e CPF) de um advogado visível para outro.
func TestBuscar_SoODono(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "trt"})
	id := a.solicitarEProcessar(t, nil)

	outro := advogado.Advogado{ID: "adv2"}
	if _, err := a.servico.Buscar(context.Background(), outro, id); !errors.Is(err, aplicacao.ErrNaoEncontrado) {
		t.Errorf("outro advogado: erro = %v; esperado ErrNaoEncontrado", err)
	}
	if _, err := a.servico.Buscar(context.Background(), a.adv, id); err != nil {
		t.Errorf("dono: erro = %v", err)
	}
}

func TestSemConectoresAtivos(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "trt"})
	a.adv.ConectoresAtivos = nil
	_, err := a.servico.Solicitar(context.Background(), a.adv, cpf)
	if !errors.Is(err, emissao.ErrSemConectoresAtivos) {
		t.Errorf("erro = %v; esperado ErrSemConectoresAtivos", err)
	}
}

// Risco: portal com captcha fora do ar (ou pulado) bloquear a emissão dos
// demais, ou aparecer para o advogado como falha que ele não causou.
func TestCaptchaForaDoAr_PodeSerPulado(t *testing.T) {
	tst := &testes.ConectorFalso{Cod: "tst", ComDesafio: true, ErroDesafio: aplicacao.ErrPortalIndisponivel}
	a := novoAmbiente(t, tst, &testes.ConectorFalso{Cod: "trt"})
	etapa, err := a.servico.ProximoCaptcha(context.Background(), a.adv, a.solicitar(t).ID)
	if err != nil || etapa == nil || !etapa.Indisponivel {
		t.Fatalf("etapa = %+v, %v; esperado Indisponivel", etapa, err)
	}
	a.solicitarEProcessar(t, nil)

	m := a.caixa.Todas()[0]
	if tst.Chamadas() != 0 || len(m.Anexos) != 1 || !strings.Contains(m.Texto, "[PULADA] Portal tst") {
		t.Errorf("chamadas tst = %d, anexos = %d, texto = %q", tst.Chamadas(), len(m.Anexos), m.Texto)
	}
	if strings.Contains(m.Assunto, "falha") {
		t.Errorf("certidão pulada não é falha: %q", m.Assunto)
	}
}

// Risco: uma conta em loop fazer o portal bloquear o IP do Atesta (que é de
// todos os clientes). O limite é por portal: muitos conectores ativos não
// podem esgotar a cota em poucos pedidos.
func TestLimiteDeConsultasAosPortais(t *testing.T) {
	tst := &testes.ConectorFalso{Cod: "tst", ComDesafio: true}
	a := novoAmbiente(t, tst, &testes.ConectorFalso{Cod: "trt", ComDesafio: true})
	var logs bytes.Buffer
	a.servico.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	ctx := context.Background()
	p := a.solicitar(t)
	for range emissao.LimiteChamadasPortais {
		if _, err := a.servico.NovoDesafio(ctx, a.adv, p.ID, "tst"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.servico.NovoDesafio(ctx, a.adv, p.ID, "tst"); !errors.Is(err, emissao.ErrMuitasChamadas) {
		t.Errorf("NovoDesafio além do limite: erro = %v", err)
	}
	if err := a.servico.ResponderCaptcha(ctx, a.adv, p.ID, "tst", aplicacao.RespostaDesafio{Token: "t", Resposta: "r"}); !errors.Is(err, emissao.ErrMuitasChamadas) {
		t.Errorf("ResponderCaptcha além do limite: erro = %v", err)
	}
	if tst.Chamadas() != 0 {
		t.Error("portal não pode ser chamado depois do limite")
	}
	if _, err := a.servico.NovoDesafio(ctx, a.adv, p.ID, "trt"); err != nil {
		t.Errorf("limite de um portal bloqueou outro: %v", err)
	}
	if err := a.servico.PularCaptcha(ctx, a.adv, p.ID, "trt"); err != nil {
		t.Fatal(err)
	}
	if etapa, err := a.servico.ProximoCaptcha(ctx, a.adv, p.ID); err != nil || !etapa.Limitado || etapa.Desafio.Token != "" {
		t.Errorf("etapa além do limite deveria vir limitada e sem captcha: %+v, %v", etapa, err)
	}
	// O alarme de produção filtra por este campo (infra/prod/observabilidade.tf).
	if !strings.Contains(logs.String(), `"evento":"limite_portais"`) {
		t.Error("bloqueio pelo limite precisa gerar o log que alimenta a métrica LimitePortaisAtingido")
	}
}

// Risco: o advogado digitar um captcha para um documento que o portal não
// aceita, ou a contagem de verificações incluir esse portal.
func TestConsultadoRecusado_FalhaSemPedirCaptcha(t *testing.T) {
	recusa := fmt.Errorf("%w: CNPJ com letras", aplicacao.ErrDadosRecusados)
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "a", ComDesafio: true, Recusa: recusa}, &testes.ConectorFalso{Cod: "b", ComDesafio: true})
	etapa, err := a.servico.ProximoCaptcha(context.Background(), a.adv, a.solicitar(t).ID)
	if err != nil || etapa == nil || etapa.Conector.Codigo() != "b" || etapa.Numero != 1 || etapa.Total != 1 {
		t.Fatalf("etapa = %+v, %v; esperado b, 1 de 1", etapa, err)
	}
	a.solicitarEProcessar(t, map[string]aplicacao.RespostaDesafio{"b": {Token: "t", Resposta: "r"}})
	if m := a.caixa.Todas()[0]; !strings.Contains(m.Texto, "CNPJ com letras") || len(m.Anexos) != 1 {
		t.Errorf("e-mail deveria explicar a recusa e trazer a outra certidão: %q", m.Texto)
	}
}

// Risco: o advogado tratar como completa uma certidão que tem limites.
func TestObservacaoDoConector_VaiNoEmail(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "trt", Aviso: "não inclui processos físicos."})
	a.solicitarEProcessar(t, nil)
	if m := a.caixa.Todas()[0]; !strings.Contains(m.Texto, "Atenção: não inclui processos físicos.") {
		t.Errorf("e-mail sem a observação: %q", m.Texto)
	}
}

// Risco: endereço e detalhes de rede do portal vazarem para o e-mail.
func TestPortalForaDoAr_EmailSemDetalheDeRede(t *testing.T) {
	erro := fmt.Errorf("%w: Post \"https://interno.exemplo/api\": dial tcp 10.0.0.1:443", aplicacao.ErrPortalIndisponivel)
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "trt", Erros: []error{erro, erro, erro}})
	a.solicitarEProcessar(t, nil)
	m := a.caixa.Todas()[0]
	if !strings.Contains(m.Texto, "portal indisponível no momento") || strings.Contains(m.Texto, "interno.exemplo") || strings.Contains(m.Texto, "10.0.0.1") {
		t.Errorf("e-mail = %q", m.Texto)
	}
}

// Risco: se nenhum portal aceitar o documento, o pedido ficar parado esperando
// um captcha que nunca vem, e o advogado sem resposta.
func TestTodosRecusam_EmailSaiSoComAsFalhas(t *testing.T) {
	recusa := fmt.Errorf("%w: CNPJ com letras", aplicacao.ErrDadosRecusados)
	c := &testes.ConectorFalso{Cod: "a", ComDesafio: true, Recusa: recusa}
	a := novoAmbiente(t, c)
	p := a.solicitar(t)
	if etapa, err := a.servico.ProximoCaptcha(context.Background(), a.adv, p.ID); err != nil || etapa != nil {
		t.Fatalf("etapa = %+v, %v; esperado nenhum captcha", etapa, err)
	}
	a.solicitarEProcessar(t, nil)
	msgs := a.caixa.Todas()
	if len(msgs) != 1 || len(msgs[0].Anexos) != 0 || !strings.Contains(msgs[0].Texto, "CNPJ com letras") {
		t.Errorf("esperado um e-mail só com a falha: %+v", msgs)
	}
	if c.Chamadas() != 0 {
		t.Error("portal que recusa o documento não pode ser chamado")
	}
}

// Risco: "trocar imagem" gastar consultas ao portal por uma certidão que não
// está mais à espera de captcha.
func TestNovoDesafio_SoParaCaptchaPendente(t *testing.T) {
	a := novoAmbiente(t, &testes.ConectorFalso{Cod: "emitido", ComDesafio: true}, &testes.ConectorFalso{Cod: "pulado", ComDesafio: true},
		&testes.ConectorFalso{Cod: "recusado", ComDesafio: true, Recusa: aplicacao.ErrDadosRecusados}, &testes.ConectorFalso{Cod: "pendente", ComDesafio: true})
	ctx := context.Background()
	p := a.solicitar(t)
	if err := a.servico.ResponderCaptcha(ctx, a.adv, p.ID, "emitido", aplicacao.RespostaDesafio{Token: "t", Resposta: "r"}); err != nil {
		t.Fatal(err)
	}
	if err := a.servico.PularCaptcha(ctx, a.adv, p.ID, "pulado"); err != nil {
		t.Fatal(err)
	}
	for _, codigo := range []string{"emitido", "pulado", "recusado", "inexistente"} {
		if _, err := a.servico.NovoDesafio(ctx, a.adv, p.ID, codigo); !errors.Is(err, aplicacao.ErrNaoEncontrado) {
			t.Errorf("%s: erro = %v; esperado ErrNaoEncontrado", codigo, err)
		}
	}
	if _, err := a.servico.NovoDesafio(ctx, a.adv, p.ID, "pendente"); err != nil {
		t.Errorf("pendente: %v", err)
	}
	a.servico.Agora = func() time.Time { return p.CriadoEm.Add(emissao.PrazoCaptcha + time.Second) }
	if _, err := a.servico.NovoDesafio(ctx, a.adv, p.ID, "pendente"); !errors.Is(err, aplicacao.ErrNaoEncontrado) {
		t.Errorf("pedido expirado: erro = %v; esperado ErrNaoEncontrado", err)
	}
}
