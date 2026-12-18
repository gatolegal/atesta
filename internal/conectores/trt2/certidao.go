package trt2

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gatolegal/atesta/internal/conectores/pdf"
)

// blocos que começam um parágrafo novo. Qualquer texto, mesmo em uma marcação
// que o portal venha a criar, cai em algum parágrafo: nada se perde.
var blocos = map[string]bool{
	"article": true, "header": true, "section": true, "footer": true, "div": true, "p": true, "br": true,
	"ul": true, "ol": true, "li": true, "table": true, "tr": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
}

// bloco é um parágrafo da certidão, com a marcação que define a aparência.
type bloco struct {
	trechos  []pdf.Trecho
	titulo   bool
	grupo    bool // nome da vara, antes da lista de processos
	processo bool
	numero   int // item de lista numerada (observações)
}

func (b bloco) texto() string {
	var s strings.Builder
	for _, t := range b.trechos {
		s.WriteString(t.Texto)
	}
	return strings.TrimSpace(s.String())
}

type certidaoLida struct {
	blocos                      []bloco
	codigo, documentoPesquisado string
}

// lerCertidao transforma o HTML do portal em parágrafos de texto puro.
func lerCertidao(html string) (certidaoLida, error) {
	d := xml.NewDecoder(strings.NewReader(html))
	// Mesmo sem Strict, o decodificador devolve os fechamentos na ordem da
	// abertura (fecha sozinho o que faltou) e recusa o que nunca abriu.
	d.Strict, d.AutoClose, d.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity

	type elemento struct{ nome, classe string }
	var lida certidaoLida
	var pilha []elemento
	var atual bloco
	var contadores []int // um por lista aberta
	dentro := func(nome, classe string) bool {
		for _, e := range pilha {
			if e.nome == nome && (classe == "" || e.classe == classe) {
				return true
			}
		}
		return false
	}
	fechar := func() {
		if atual.texto() != "" {
			lida.blocos = append(lida.blocos, atual)
		}
		atual = bloco{}
	}
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return lida, fmt.Errorf("HTML da certidão: %w", err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			e := elemento{nome: strings.ToLower(t.Name.Local)}
			for _, a := range t.Attr {
				if a.Name.Local == "class" {
					e.classe = a.Value
				}
			}
			if blocos[e.nome] {
				fechar()
			}
			switch e.nome {
			case "ul", "ol":
				contadores = append(contadores, 0)
			case "li":
				if n := len(contadores); n > 0 && dentro("ol", "") {
					contadores[n-1]++
					atual.numero = contadores[n-1]
				}
				atual.processo = dentro("ul", "processos-certidao")
			case "h1", "h2", "h3", "h4", "h5", "h6":
				atual.titulo = true
			case "p":
				atual.grupo = e.classe == "grupo-de-processos-certidao"
			}
			pilha = append(pilha, e)
		case xml.EndElement:
			nome := strings.ToLower(t.Name.Local)
			if blocos[nome] {
				fechar()
			}
			if (nome == "ul" || nome == "ol") && len(contadores) > 0 {
				contadores = contadores[:len(contadores)-1]
			}
			if len(pilha) > 0 {
				pilha = pilha[:len(pilha)-1]
			}
		case xml.CharData:
			if dentro("script", "") || dentro("style", "") {
				continue
			}
			texto := string(t)
			atual.trechos = append(atual.trechos, pdf.Trecho{Texto: texto, Negrito: atual.titulo || dentro("strong", "") || dentro("b", "")})
			if dentro("span", "codigo-certidao") {
				lida.codigo += texto
			}
			if dentro("span", "documento-pesquisado-certidao") {
				lida.documentoPesquisado += texto
			}
		}
	}
	fechar()
	return lida, nil
}

// refereSeA confere o documento pesquisado; se o portal mudar a marcação, ele
// ainda precisa aparecer no texto.
func (l certidaoLida) refereSeA(documento string) bool {
	if l.documentoPesquisado != "" {
		return soDigitos(l.documentoPesquisado) == soDigitos(documento)
	}
	for _, b := range l.blocos {
		if strings.Contains(b.texto(), documento) {
			return true
		}
	}
	return false
}

// gerarPDF confere se a certidão é a pedida e a reproduz em PDF.
func gerarPDF(html, codigo, documento, urlVerificacao string, agora time.Time) ([]byte, error) {
	lida, err := lerCertidao(html)
	if err != nil {
		return nil, err
	}
	// Entregar a certidão de outra pessoa é o pior erro possível aqui.
	if soDigitos(lida.codigo) != codigo {
		return nil, errors.New("certidão com código de verificação diferente do emitido")
	}
	if !lida.refereSeA(documento) {
		return nil, errors.New("certidão de um documento diferente do pesquisado")
	}

	doc := pdf.Novo("Certidão de Ações Trabalhistas TRT2 "+lida.codigo, []string{
		"Texto integral da certidão emitida pelo portal do TRT da 2ª Região, reproduzido em PDF pelo Atesta.",
		"Confira a autenticidade em " + urlVerificacao + " com o código " + lida.codigo,
	}, agora)
	for i := 0; i < len(lida.blocos); i++ {
		b := lida.blocos[i]
		switch {
		case b.processo:
			var numeros []string
			for ; i < len(lida.blocos) && lida.blocos[i].processo; i++ {
				numeros = append(numeros, lida.blocos[i].texto())
			}
			i--
			doc.Colunas(9, 3, numeros)
		case b.titulo:
			doc.Paragrafo(pdf.Estilo{Tamanho: 13, Centrado: true}, b.trechos...)
		case b.grupo:
			doc.Paragrafo(pdf.Estilo{Tamanho: 10, Compacto: true, ComProximo: true}, b.trechos...)
		case b.numero > 0:
			numero := pdf.Trecho{Texto: fmt.Sprintf("%d. ", b.numero)}
			doc.Paragrafo(pdf.Estilo{Tamanho: 8.5, Recuo: 10}, append([]pdf.Trecho{numero}, b.trechos...)...)
		default:
			doc.Paragrafo(pdf.Estilo{Tamanho: 10.5}, b.trechos...)
		}
	}
	return doc.Bytes()
}

func soDigitos(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
}
