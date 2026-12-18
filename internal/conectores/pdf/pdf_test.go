package pdf_test

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gatolegal/atesta/internal/conectores/pdf"
)

var criado = time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)

// paginas descomprime o conteúdo de cada página.
func paginas(t *testing.T, arquivo []byte) []string {
	t.Helper()
	var lista []string
	for _, m := range regexp.MustCompile(`(?s)/FlateDecode >>\nstream\n(.*?)\nendstream`).FindAllSubmatch(arquivo, -1) {
		r, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		lista = append(lista, string(b))
	}
	return lista
}

func texto(t *testing.T, pagina string) string {
	t.Helper()
	var b strings.Builder
	for _, l := range strings.Split(pagina, "\n") {
		for _, m := range regexp.MustCompile(`<([0-9a-f]*)> Tj`).FindAllStringSubmatch(l, -1) {
			bruto, err := hex.DecodeString(m[1])
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range bruto {
				b.WriteRune(rune(c)) // Latin-1
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Risco: perder ou embaralhar texto na quebra de linha e de página.
func TestParagrafo_PreservaOTextoNasQuebras(t *testing.T) {
	d := pdf.Novo("Teste", nil, criado)
	var esperado []string
	for i := range 3000 {
		esperado = append(esperado, fmt.Sprintf("ação%d", i))
	}
	d.Paragrafo(pdf.Estilo{Tamanho: 11}, pdf.Trecho{Texto: strings.Join(esperado, " ")})
	b, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var tudo []string
	ps := paginas(t, b)
	for i, p := range ps {
		conteudo := texto(t, p)
		rodape := fmt.Sprintf("Página %d de %d", i+1, len(ps))
		if !strings.Contains(conteudo, rodape) {
			t.Errorf("página sem rodapé %q", rodape)
		}
		tudo = append(tudo, strings.Fields(strings.Replace(conteudo, rodape, "", 1))...)
	}
	if len(ps) < 2 || strings.Join(tudo, " ") != strings.Join(esperado, " ") {
		t.Errorf("texto alterado em %d páginas: %d palavras, esperado %d", len(ps), len(tudo), len(esperado))
	}
}

// Risco: juntar palavras ou separar pontuação ao trocar de negrito para normal.
func TestParagrafo_EstilosMisturados(t *testing.T) {
	d := pdf.Novo("Teste", nil, criado)
	d.Paragrafo(pdf.Estilo{Tamanho: 10}, pdf.Trecho{Texto: "até hoje "}, pdf.Trecho{Texto: "CONSTAM", Negrito: true}, pdf.Trecho{Texto: " ações"})
	d.Paragrafo(pdf.Estilo{Tamanho: 10}, pdf.Trecho{Texto: "CNPJ", Negrito: true}, pdf.Trecho{Texto: ": 33"})
	b, _ := d.Bytes()
	got := texto(t, paginas(t, b)[0])
	if !strings.Contains(got, "até hoje CONSTAM ações\n") || !strings.Contains(got, "CNPJ: 33\n") {
		t.Errorf("texto = %q", got)
	}
}

// Risco: texto do portal injetar comandos no PDF, ou sumir sem aviso.
func TestTexto_NaoInjetaComandosEMostraOQueNaoConverte(t *testing.T) {
	d := pdf.Novo(") /JS (x", nil, criado)
	d.Paragrafo(pdf.Estilo{Tamanho: 10}, pdf.Trecho{Texto: ") Tj ET (\x00 漢 – ª"})
	d.Paragrafo(pdf.Estilo{Tamanho: 10}, pdf.Trecho{Texto: strings.Repeat("W", 500)})
	b, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("/JS (x")) {
		t.Error("título não foi codificado")
	}
	got := texto(t, paginas(t, b)[0])
	if !strings.Contains(got, ") Tj ET ( ? \u0096 ª") {
		t.Errorf("texto = %q", got)
	}
	if n := strings.Count(got, "W"); n != 500 {
		t.Errorf("palavra longa perdeu letras: %d de 500", n)
	}
}

// Risco: leitor recusar o arquivo por tabela de posições errada.
func TestBytes_TabelaDePosicoesConfere(t *testing.T) {
	d := pdf.Novo("Teste", []string{"rodapé"}, criado)
	d.Colunas(9, 3, strings.Split(strings.Repeat("1000000-00.2026.5.02.0001 ", 900), " "))
	b, _ := d.Bytes()
	inicio, _ := strconv.Atoi(regexp.MustCompile(`startxref\n(\d+)`).FindStringSubmatch(string(b))[1])
	if !bytes.HasPrefix(b[inicio:], []byte("xref\n")) {
		t.Fatal("startxref não aponta para a tabela")
	}
	for i, m := range regexp.MustCompile(`(\d{10}) 00000 n`).FindAllSubmatch(b[inicio:], -1) {
		p, _ := strconv.Atoi(string(m[1]))
		if !bytes.HasPrefix(b[p:], fmt.Appendf(nil, "%d 0 obj\n", i+1)) {
			t.Errorf("objeto %d fora da posição", i+1)
		}
	}
}

// Risco: um texto longo sem espaços estourar o prazo da Lambda.
func TestParagrafo_TextoLongoSemEspacosEhLinear(t *testing.T) {
	d := pdf.Novo("Teste", nil, criado)
	inicio := time.Now()
	d.Paragrafo(pdf.Estilo{Tamanho: 10}, pdf.Trecho{Texto: strings.Repeat("W", 100_000)})
	if gasto := time.Since(inicio); gasto > 5*time.Second {
		t.Errorf("100 KB levou %v", gasto)
	}
}

// Risco: rodapé duplicado se o documento for gerado duas vezes.
func TestBytes_PodeRepetir(t *testing.T) {
	d := pdf.Novo("Teste", []string{"rodapé"}, criado)
	d.Paragrafo(pdf.Estilo{Tamanho: 10}, pdf.Trecho{Texto: "ação"})
	a, _ := d.Bytes()
	b, _ := d.Bytes()
	if !bytes.Equal(a, b) {
		t.Error("segunda geração diferente da primeira")
	}
}
