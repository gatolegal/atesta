// Package extracao lê o CPF ou CNPJ, o nome, o RG, o nome da mãe e o nascimento
// do titular em um documento enviado pelo advogado. É um atalho para a digitação:
// quem confirma os dados é sempre o advogado, e nada do arquivo é guardado.
package extracao

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/advogado"
	"github.com/gatolegal/atesta/internal/dominio/documento"
)

const (
	// LimiteArquivo fica abaixo dos 6 MB que a Lambda aceita, já que o corpo
	// chega a ela em base64 (um terço maior).
	LimiteArquivo = 4 << 20

	// Por advogado. O teto do dia impede uma conta de gastar sozinha a cota
	// gratuita de todos: pela tabela de preços, uma leitura com 3 imagens custa
	// cerca de 50 dos 10.000 neurons diários (estimado, não medido).
	LimiteLeituras    = 20
	JanelaLeituras    = time.Hour
	LimiteLeiturasDia = 50
	JanelaLeiturasDia = 24 * time.Hour

	tamanhoNome = 200
)

var (
	ErrTipoInvalido    = errors.New("arquivo não é JPEG, PNG, WebP nem PDF")
	ErrMuitasLeituras  = errors.New("muitas leituras de documento; tente mais tarde")
	ErrNadaEncontrado  = errors.New("nenhum CPF, CNPJ ou nome legível no documento")
	tiposAceitos       = []string{"image/jpeg", "image/png", "image/webp", "application/pdf"}
	formatoRG          = regexp.MustCompile(`^([A-Z]{2}-?)?([0-9]{5,12}|[0-9]{1,3}(\.[0-9]{3}){1,3})(-?[0-9X])?$`) // ex.: 28.415.903-7, MG-12.345.678
	caracteresEstranho = func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" .'’&-,/()", r)
	}
)

// Servico reúne as dependências da leitura.
type Servico struct {
	Extrator  aplicacao.ExtratorDocumentos
	Limitador aplicacao.LimitadorTaxa
	Log       *slog.Logger
}

// Dados é o que foi lido. Documento só vem preenchido se os dígitos conferem.
// RG, Mae e Nascimento (dd/mm/aaaa), só junto de um CPF. O RG não tem dígito
// verificador nacional: quem confere é o advogado.
type Dados struct{ Documento, Nome, RG, Mae, Nascimento string }

// Ler confere o arquivo, chama a IA e valida a resposta, que é só um palpite:
// o modelo pode errar, e o documento pode trazer texto feito para enganá-lo.
func (s *Servico) Ler(ctx context.Context, adv advogado.Advogado, conteudo []byte) (Dados, error) {
	tipo := http.DetectContentType(conteudo) // pelo conteúdo, não pelo que o navegador diz
	if !slices.Contains(tiposAceitos, tipo) {
		return Dados{}, ErrTipoInvalido
	}
	if err := s.permitir(ctx, adv); err != nil {
		return Dados{}, err
	}
	lido, err := s.Extrator.Extrair(ctx, aplicacao.Arquivo{Tipo: tipo, Conteudo: conteudo})
	if err != nil {
		return Dados{}, err
	}
	d := Dados{Nome: limparNome(lido.Nome)}
	doc, err := documento.Novo(lido.Documento)
	if err == nil {
		d.Documento = doc.Formatado()
		if doc.EhPessoaFisica() {
			d.Nascimento = limparNascimento(lido.Nascimento, time.Now())
			d.RG = limparRG(lido.RG, doc)
			if mae := limparNome(lido.Mae); mae != d.Nome { // o modelo repetiu o titular
				d.Mae = mae
			}
		}
	}
	s.Log.InfoContext(ctx, "documento lido", "evento", "extracao", "tipo", tipo, "com_documento", d.Documento != "", "com_nome", d.Nome != "", "com_nascimento", d.Nascimento != "", "com_rg", d.RG != "", "com_mae", d.Mae != "")
	if d == (Dados{}) {
		return d, ErrNadaEncontrado
	}
	return d, nil
}

// permitir conta a hora antes do dia: a tentativa barrada pela hora não gasta o dia.
func (s *Servico) permitir(ctx context.Context, adv advogado.Advogado) error {
	for _, l := range []struct {
		chave  string
		limite int
		janela time.Duration
	}{{"extracao:", LimiteLeituras, JanelaLeituras}, {"extracao-dia:", LimiteLeiturasDia, JanelaLeiturasDia}} {
		ok, err := s.Limitador.Permitir(ctx, l.chave+adv.ID, l.limite, l.janela)
		if err != nil {
			return fmt.Errorf("limitador: %w", err)
		}
		if !ok {
			return ErrMuitasLeituras
		}
	}
	return nil
}

// limparNascimento descarta o que não é uma data possível de nascimento (a
// validade da CNH, por exemplo, costuma estar no futuro).
func limparNascimento(data string, agora time.Time) string {
	t, err := time.Parse("02/01/2006", strings.TrimSpace(data))
	if err != nil || t.Year() < 1900 || t.After(agora) {
		return ""
	}
	return t.Format("02/01/2006")
}

// limparRG tira o órgão emissor e descarta o que não parece um RG. Na nova
// identidade (CIN) o número é o próprio CPF, que os portais não aceitam como RG.
// A sigla do estado (MG-) fica: faz parte do número, e o TJSP aceita texto.
func limparRG(rg string, cpf documento.Documento) string {
	campos := strings.Fields(strings.ToUpper(rg))
	if len(campos) == 0 || !formatoRG.MatchString(campos[0]) {
		return ""
	}
	digitos := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, campos[0])
	if digitos == cpf.Numero() {
		return ""
	}
	return campos[0]
}

func limparNome(nome string) string {
	nome = strings.Join(strings.Fields(nome), " ")
	if len(nome) > tamanhoNome || strings.ContainsFunc(nome, caracteresEstranho) {
		return ""
	}
	return nome
}
