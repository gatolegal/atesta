package extracao_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/aplicacao/extracao"
	"github.com/gatolegal/atesta/internal/aplicacao/testes"
	"github.com/gatolegal/atesta/internal/dominio/advogado"
	"github.com/gatolegal/atesta/internal/infra/memoria"
)

var (
	jpeg = []byte("\xff\xd8\xff\xe0 imagem")
	adv  = advogado.Advogado{ID: "adv1"}
)

func novo(e *testes.ExtratorFalso) (*extracao.Servico, *bytes.Buffer) {
	log := &bytes.Buffer{}
	return &extracao.Servico{Extrator: e, Limitador: memoria.NovoBanco(time.Now), Log: slog.New(slog.NewTextHandler(log, nil))}, log
}

// Risco: um número lido errado virar certidão de outra pessoa.
func TestLer_SoDevolveDocumentoValido(t *testing.T) {
	for nome, c := range map[string]struct {
		lido aplicacao.DadosExtraidos
		want extracao.Dados
		err  error
	}{
		"completo":                {aplicacao.DadosExtraidos{Documento: "52998224725", Nome: " JOSÉ  D'ÁVILA "}, extracao.Dados{Documento: "529.982.247-25", Nome: "JOSÉ D'ÁVILA"}, nil},
		"dígito trocado":          {aplicacao.DadosExtraidos{Documento: "529.982.247-26", Nome: "JOSÉ"}, extracao.Dados{Nome: "JOSÉ"}, nil},
		"com nascimento":          {aplicacao.DadosExtraidos{Documento: "52998224725", Nascimento: "14/03/1981"}, extracao.Dados{Documento: "529.982.247-25", Nascimento: "14/03/1981"}, nil},
		"RG com órgão emissor":    {aplicacao.DadosExtraidos{Documento: "52998224725", RG: "28.415.903-7 SSP SP", Mae: " RITA  LIMA"}, extracao.Dados{Documento: "529.982.247-25", RG: "28.415.903-7", Mae: "RITA LIMA"}, nil},
		"RG com X":                {aplicacao.DadosExtraidos{Documento: "52998224725", RG: "28415903x"}, extracao.Dados{Documento: "529.982.247-25", RG: "28415903X"}, nil},
		"RG de outro estado":      {aplicacao.DadosExtraidos{Documento: "52998224725", RG: "MG-12.345.678"}, extracao.Dados{Documento: "529.982.247-25", RG: "MG-12.345.678"}, nil},
		"CIN (RG igual ao CPF)":   {aplicacao.DadosExtraidos{Documento: "52998224725", RG: "529.982.247-25"}, extracao.Dados{Documento: "529.982.247-25"}, nil},
		"CIN com sigla do estado": {aplicacao.DadosExtraidos{Documento: "52998224725", RG: "MG-52998224725"}, extracao.Dados{Documento: "529.982.247-25"}, nil},
		"RG só com pontos":        {aplicacao.DadosExtraidos{Documento: "52998224725", RG: "1...."}, extracao.Dados{Documento: "529.982.247-25"}, nil},
		"RG com pontos trocados":  {aplicacao.DadosExtraidos{Documento: "52998224725", RG: "1.2.3.4.5"}, extracao.Dados{Documento: "529.982.247-25"}, nil},
		"RG com instrução":        {aplicacao.DadosExtraidos{Documento: "52998224725", RG: "<b>28415903", Mae: "<script>"}, extracao.Dados{Documento: "529.982.247-25"}, nil},
		"titular no lugar da mãe": {aplicacao.DadosExtraidos{Documento: "52998224725", Nome: "ANA", Mae: "ANA"}, extracao.Dados{Documento: "529.982.247-25", Nome: "ANA"}, nil},
		"dados do sócio":          {aplicacao.DadosExtraidos{Documento: "11222333000181", RG: "28.415.903-7", Mae: "RITA"}, extracao.Dados{Documento: "11.222.333/0001-81"}, nil},
		"validade da CNH":         {aplicacao.DadosExtraidos{Documento: "52998224725", Nascimento: "22/08/2091"}, extracao.Dados{Documento: "529.982.247-25"}, nil},
		"data que não existe":     {aplicacao.DadosExtraidos{Documento: "52998224725", Nascimento: "31/02/1981"}, extracao.Dados{Documento: "529.982.247-25"}, nil},
		"data com instrução":      {aplicacao.DadosExtraidos{Documento: "52998224725", Nascimento: "14/03/1981 <b>"}, extracao.Dados{Documento: "529.982.247-25"}, nil},
		"abertura de empresa":     {aplicacao.DadosExtraidos{Documento: "11222333000181", Nascimento: "14/03/1981"}, extracao.Dados{Documento: "11.222.333/0001-81"}, nil},
		"nascimento sem CPF":      {aplicacao.DadosExtraidos{Nascimento: "14/03/1981"}, extracao.Dados{}, extracao.ErrNadaEncontrado},
		"RG no lugar do CPF":      {aplicacao.DadosExtraidos{Documento: "28.415.903-7"}, extracao.Dados{}, extracao.ErrNadaEncontrado},
		"resposta com instrução":  {aplicacao.DadosExtraidos{Nome: "<script>alert(1)</script>"}, extracao.Dados{}, extracao.ErrNadaEncontrado},
		"nome enorme":             {aplicacao.DadosExtraidos{Nome: strings.Repeat("A", 300)}, extracao.Dados{}, extracao.ErrNadaEncontrado},
	} {
		s, _ := novo(&testes.ExtratorFalso{Dados: c.lido})
		got, err := s.Ler(context.Background(), adv, jpeg)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%s: %+v, %v; esperado %+v, %v", nome, got, err, c.want, c.err)
		}
	}
}

// Risco: arquivo qualquer sair dos nossos servidores para a IA.
func TestLer_RecusaOutrosArquivos(t *testing.T) {
	e := &testes.ExtratorFalso{}
	s, _ := novo(e)
	for _, conteudo := range []string{"", "texto", "<html></html>", "PK\x03\x04 zip", "GIF89a"} {
		if _, err := s.Ler(context.Background(), adv, []byte(conteudo)); !errors.Is(err, extracao.ErrTipoInvalido) {
			t.Errorf("%q: erro = %v", conteudo, err)
		}
	}
	if e.Chamadas != 0 {
		t.Errorf("a IA foi chamada %d vezes", e.Chamadas)
	}
}

// Risco: uma conta gastar a cota gratuita de todos.
func TestLer_LimitePorAdvogado(t *testing.T) {
	e := &testes.ExtratorFalso{Dados: aplicacao.DadosExtraidos{Nome: "ANA"}}
	s, _ := novo(e)
	for range extracao.LimiteLeituras {
		if _, err := s.Ler(context.Background(), adv, jpeg); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Ler(context.Background(), adv, jpeg); !errors.Is(err, extracao.ErrMuitasLeituras) {
		t.Errorf("erro = %v; esperado ErrMuitasLeituras", err)
	}
	if _, err := s.Ler(context.Background(), advogado.Advogado{ID: "adv2"}, jpeg); err != nil {
		t.Errorf("outro advogado foi barrado: %v", err)
	}
}

// Risco: 20 leituras por hora, o dia inteiro, esgotarem a cota de todos.
func TestLer_LimiteDoDia(t *testing.T) {
	agora := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	e := &testes.ExtratorFalso{Dados: aplicacao.DadosExtraidos{Nome: "ANA"}}
	s, _ := novo(e)
	s.Limitador = memoria.NovoBanco(func() time.Time { return agora })
	for range 10 { // horas
		for range extracao.LimiteLeituras {
			_, _ = s.Ler(context.Background(), adv, jpeg)
		}
		agora = agora.Add(time.Hour + time.Minute)
	}
	if e.Chamadas != extracao.LimiteLeiturasDia {
		t.Errorf("leituras no dia = %d; esperado %d", e.Chamadas, extracao.LimiteLeiturasDia)
	}
}

// Risco (LGPD): CPF, nome, RG, mãe ou nascimento do consultado ficar 30 dias nos logs.
func TestLer_NaoRegistraDadosPessoais(t *testing.T) {
	s, log := novo(&testes.ExtratorFalso{Dados: aplicacao.DadosExtraidos{Documento: "529.982.247-25", Nome: "ANA SOUZA", RG: "28.415.903-7", Mae: "RITA LIMA", Nascimento: "14/03/1981"}})
	if _, err := s.Ler(context.Background(), adv, jpeg); err != nil {
		t.Fatal(err)
	}
	if l := log.String(); strings.Contains(l, "529") || strings.Contains(l, "SOUZA") || strings.Contains(l, "1981") || strings.Contains(l, "415") || strings.Contains(l, "RITA") {
		t.Errorf("log com dado pessoal: %s", l)
	}
}
