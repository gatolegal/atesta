// Package pdf gera documentos de texto simples (A4, Helvetica) para portais
// que devolvem a certidão como página, não como arquivo. Só usa a biblioteca
// padrão: as alternativas prontas trariam várias dependências para um
// documento que é só texto.
package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"time"
)

const (
	largura, altura   = 595.28, 841.89 // A4 em pontos
	margem            = 56.0
	margemRodape      = 78.0
	larguraUtil       = largura - 2*margem
	entrelinha        = 1.35
	tamanhoRodape     = 7.5
	espacoEntreBlocos = 6.0
)

// Trecho é um pedaço de texto com um só estilo.
type Trecho struct {
	Texto   string
	Negrito bool
}

// Estilo de um parágrafo.
type Estilo struct {
	Tamanho    float64
	Centrado   bool
	Recuo      float64
	Compacto   bool // sem espaço depois
	ComProximo bool // não deixa o parágrafo sozinho no fim da página (títulos de grupo)
}

// Documento acumula os blocos; Bytes devolve o arquivo.
type Documento struct {
	titulo  string
	rodape  []string
	criado  time.Time
	paginas []*bytes.Buffer
	y       float64
}

// Novo cria o documento. O rodapé se repete em todas as páginas.
func Novo(titulo string, rodape []string, criado time.Time) *Documento {
	d := &Documento{titulo: titulo, rodape: rodape, criado: criado}
	d.novaPagina()
	return d
}

func (d *Documento) novaPagina() {
	d.paginas = append(d.paginas, &bytes.Buffer{})
	d.y = altura - margem
}

// garantir abre outra página se não couber a altura pedida.
func (d *Documento) garantir(h float64) {
	if d.y-h < margemRodape {
		d.novaPagina()
	}
}

type palavra struct {
	texto   []byte // já em WinAnsi
	negrito bool
	colada  bool // continua a palavra anterior (sem espaço antes)
}

// Paragrafo escreve o texto com quebra de linha automática.
func (d *Documento) Paragrafo(e Estilo, trechos ...Trecho) {
	palavras := separar(trechos, e.Tamanho, larguraUtil-e.Recuo)
	if len(palavras) == 0 {
		return
	}
	passo := e.Tamanho * entrelinha
	if e.ComProximo {
		d.garantir(3 * passo)
	}
	for len(palavras) > 0 {
		n, w := 1, medir(palavras[0].texto, palavras[0].negrito, e.Tamanho)
		for n < len(palavras) {
			acrescimo := medir(palavras[n].texto, palavras[n].negrito, e.Tamanho)
			if !palavras[n].colada {
				acrescimo += medir([]byte{' '}, palavras[n].negrito, e.Tamanho)
			}
			if w+acrescimo > larguraUtil-e.Recuo {
				break
			}
			w += acrescimo
			n++
		}
		d.garantir(passo)
		d.y -= passo
		x := margem + e.Recuo
		if e.Centrado {
			x = (largura - w) / 2
		}
		d.linha(x, e.Tamanho, palavras[:n])
		palavras = palavras[n:]
	}
	if !e.Compacto {
		d.y -= espacoEntreBlocos
	}
}

// Colunas distribui itens curtos (números de processo) em n colunas, lendo da
// esquerda para a direita.
func (d *Documento) Colunas(tamanho float64, n int, itens []string) {
	passo := tamanho * entrelinha
	for i := 0; i < len(itens); i += n {
		d.garantir(passo)
		d.y -= passo
		for j, item := range itens[i:min(i+n, len(itens))] {
			d.linha(margem+float64(j)*larguraUtil/float64(n), tamanho, []palavra{{texto: winAnsi(item)}})
		}
	}
	d.y -= espacoEntreBlocos
}

func (d *Documento) linha(x, tamanho float64, palavras []palavra) {
	b := d.paginas[len(d.paginas)-1]
	fmt.Fprintf(b, "BT 1 0 0 1 %.2f %.2f Tm", x, d.y)
	for i := 0; i < len(palavras); {
		negrito := palavras[i].negrito
		var texto []byte
		for ; i < len(palavras) && palavras[i].negrito == negrito; i++ {
			if i > 0 && !palavras[i].colada {
				texto = append(texto, ' ')
			}
			texto = append(texto, palavras[i].texto...)
		}
		fonte := "F1"
		if negrito {
			fonte = "F2"
		}
		fmt.Fprintf(b, " /%s %.2f Tf <%x> Tj", fonte, tamanho, texto)
	}
	b.WriteString(" ET\n")
}

// Bytes monta o arquivo. A mesma entrada gera sempre os mesmos bytes.
func (d *Documento) Bytes() ([]byte, error) {
	var out bytes.Buffer
	var posicoes []int
	objeto := func(conteudo string) {
		posicoes = append(posicoes, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(posicoes), conteudo)
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	const primeiraPagina = 6 // 1 catálogo, 2 páginas, 3 e 4 fontes, 5 informações
	var filhos strings.Builder
	for i := range d.paginas {
		fmt.Fprintf(&filhos, "%d 0 R ", primeiraPagina+2*i)
	}
	objeto("<< /Type /Catalog /Pages 2 0 R /Lang (pt-BR) >>")
	objeto(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [ %s] >>", len(d.paginas), filhos.String()))
	for _, fonte := range []string{"Helvetica", "Helvetica-Bold"} {
		objeto("<< /Type /Font /Subtype /Type1 /Encoding /WinAnsiEncoding /BaseFont /" + fonte + " >>")
	}
	objeto(fmt.Sprintf("<< /Title <%x> /Producer (Atesta) /CreationDate (D:%sZ) >>",
		winAnsi(d.titulo), d.criado.UTC().Format("20060102150405")))

	for i, pagina := range d.paginas {
		var rodape, comprimido bytes.Buffer // a página não muda: Bytes pode ser chamado de novo
		d.escreverRodape(&rodape, i+1)
		z := zlib.NewWriter(&comprimido)
		for _, parte := range [][]byte{pagina.Bytes(), rodape.Bytes()} {
			if _, err := z.Write(parte); err != nil {
				return nil, err
			}
		}
		if err := z.Close(); err != nil {
			return nil, err
		}
		objeto(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
			largura, altura, primeiraPagina+2*i+1))
		objeto(fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", comprimido.Len(), comprimido.String()))
	}

	inicio := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(posicoes)+1)
	for _, p := range posicoes {
		fmt.Fprintf(&out, "%010d 00000 n \n", p)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(posicoes)+1, inicio)
	return out.Bytes(), nil
}

func (d *Documento) escreverRodape(b *bytes.Buffer, numero int) {
	linhas := append(append([]string(nil), d.rodape...), fmt.Sprintf("Página %d de %d", numero, len(d.paginas)))
	y := margemRodape - 22
	fmt.Fprintf(b, "0.6 w %.2f %.2f m %.2f %.2f l S\n", margem, y+12, largura-margem, y+12)
	for _, l := range linhas {
		texto := winAnsi(l)
		x := (largura - medir(texto, false, tamanhoRodape)) / 2
		fmt.Fprintf(b, "BT 1 0 0 1 %.2f %.2f Tm /F1 %.2f Tf <%x> Tj ET\n", x, y, tamanhoRodape, texto)
		y -= tamanhoRodape * entrelinha
	}
}

// separar quebra os trechos em palavras, preservando junções sem espaço entre
// trechos ("<b>CNPJ</b>: 33"). Palavra maior que a linha é cortada.
func separar(trechos []Trecho, tamanho, limite float64) []palavra {
	var lista []palavra
	espaco := true
	for _, t := range trechos {
		for _, campo := range strings.FieldsFunc(marcarEspacos(t.Texto), func(r rune) bool { return r == 0 }) {
			if campo == " " {
				espaco = true
				continue
			}
			texto := winAnsi(campo)
			colada := !espaco && len(lista) > 0
			for len(texto) > 0 {
				// Soma letra a letra: medir o resto inteiro a cada corte seria
				// quadrático em um texto longo sem espaços.
				n, w := 0, 0.0
				for n < len(texto) {
					w += medir(texto[n:n+1], t.Negrito, tamanho)
					if n > 0 && w > limite {
						break
					}
					n++
				}
				lista = append(lista, palavra{texto: texto[:n], negrito: t.Negrito, colada: colada})
				texto, colada = texto[n:], true
			}
			espaco = false
		}
	}
	return lista
}

// marcarEspacos isola cada sequência de espaços (não o espaço rígido) como um
// campo " ", separado por NUL dos demais.
func marcarEspacos(s string) string {
	var b strings.Builder
	emEspaco := false
	for _, r := range s {
		if r == 0 {
			continue
		}
		if r == ' ' || r == '\n' || r == '\t' || r == '\r' {
			if !emEspaco {
				b.WriteString("\x00 \x00")
			}
			emEspaco = true
			continue
		}
		emEspaco = false
		b.WriteRune(r)
	}
	return b.String()
}
