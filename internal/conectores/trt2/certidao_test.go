package trt2

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Risco: a conversão perder texto da certidão (um processo a menos muda o
// sentido do documento), inclusive em marcação que o portal ainda não usa.
func TestLerCertidao_NenhumTextoSePerde(t *testing.T) {
	conferirTexto(t, "testdata/certidao.json", true)
	conferirTexto(t, "testdata/certidao-cpf-negativa.json", false)
}

func conferirTexto(t *testing.T, arquivo string, temProcessos bool) {
	t.Helper()
	b, err := os.ReadFile(arquivo) // #nosec G304 -- fixture fixa
	if err != nil {
		t.Fatal(err)
	}
	var c struct{ ConteudoHTML string }
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	html := strings.Replace(c.ConteudoHTML, "</article>", "<table><tr><td>célula nova</td></tr></table>solto</article>", 1)

	lida, err := lerCertidao(html)
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	processos := 0
	for _, b := range lida.blocos {
		got.WriteString(b.texto())
		if b.processo {
			processos++
		}
	}
	semEspacos := func(s string) string { return strings.Join(strings.Fields(s), "") }
	esperado := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(html, "")
	esperado = strings.ReplaceAll(esperado, "&#xa0;", "\u00a0")
	if semEspacos(got.String()) != semEspacos(esperado) {
		t.Errorf("texto diferente do original:\n%s\n---\n%s", got.String(), esperado)
	}
	if n := len(regexp.MustCompile(`<li>\d{7}-`).FindAllString(html, -1)); processos != n || (n > 0) != temProcessos {
		t.Errorf("processos = %d; esperado %d", processos, n)
	}
}

// Risco: trocar "NÃO CONSTAM" por "CONSTAM", ou o contrário.
func TestLerCertidao_PreservaONaoConstam(t *testing.T) {
	for arquivo, esperado := range map[string]string{"certidao.json": "data CONSTAM as", "certidao-cpf-negativa.json": "data NÃO CONSTAM ações"} {
		b, err := os.ReadFile("testdata/" + arquivo)
		if err != nil {
			t.Fatal(err)
		}
		var c struct{ ConteudoHTML string }
		if err := json.Unmarshal(b, &c); err != nil {
			t.Fatal(err)
		}
		lida, err := lerCertidao(c.ConteudoHTML)
		if err != nil {
			t.Fatal(err)
		}
		var tudo strings.Builder
		for _, b := range lida.blocos {
			tudo.WriteString(b.texto() + "\n")
		}
		if !strings.Contains(tudo.String(), esperado) {
			t.Errorf("%s: esperado %q", arquivo, esperado)
		}
	}
}

// Risco: marcação mal fechada vazar para o resto do documento e confundir a
// conferência do código ou do documento pesquisado.
func TestLerCertidao_MarcacaoMalFechada(t *testing.T) {
	lida, err := lerCertidao(`<article><p><span class="codigo-certidao">123</p><p>456</p></article>`)
	if err != nil || lida.codigo != "123" || len(lida.blocos) != 2 {
		t.Errorf("span sem fechar vazou: código %q, %d blocos, %v", lida.codigo, len(lida.blocos), err)
	}
	if _, err := lerCertidao(`<article><p>123</b></p></article>`); err == nil {
		t.Error("fechamento sem abertura deveria ser recusado")
	}
}
