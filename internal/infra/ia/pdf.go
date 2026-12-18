package ia

import (
	"bytes"
	"image/jpeg"
	"regexp"

	"github.com/gatolegal/atesta/internal/dominio/documento"
)

const (
	maxImagens   = 3   // frente, verso e mais uma
	ladoMinimo   = 300 // abaixo disso é logotipo ou assinatura
	inicioStream = "stream"
	fimStream    = "endstream"
)

// imagensPDF devolve os JPEGs do PDF, na ordem do arquivo. O PDF guarda um
// JPEG inteiro, sem recodificar, entre "stream" e "endstream", então não é
// preciso interpretar o resto. Imagens em outro formato ficam de fora.
func imagensPDF(pdf []byte) [][]byte {
	var imagens [][]byte
	for len(imagens) < maxImagens {
		i := bytes.Index(pdf, []byte(inicioStream))
		if i < 0 {
			break
		}
		pdf = pdf[i+len(inicioStream):]
		fim := bytes.Index(pdf, []byte(fimStream))
		if fim < 0 {
			break
		}
		conteudo := bytes.TrimLeft(pdf[:fim], "\r\n")
		pdf = pdf[fim+len(fimStream):]
		// DecodeConfig lê só o cabeçalho: não abre a imagem na memória.
		if c, err := jpeg.DecodeConfig(bytes.NewReader(conteudo)); err == nil && min(c.Width, c.Height) >= ladoMinimo {
			imagens = append(imagens, conteudo)
		}
	}
	return imagens
}

var candidatos = regexp.MustCompile(`[0-9A-Z]{2,3}\.?[0-9A-Z]{3}\.?[0-9A-Z]{3}[/-]?[0-9A-Z]{2,4}-?[0-9]{0,2}`)

// temDocumento diz se o texto traz algum CPF ou CNPJ válido.
func temDocumento(texto string) bool {
	for _, c := range candidatos.FindAllString(texto, -1) {
		if _, err := documento.Novo(c); err == nil {
			return true
		}
	}
	return false
}
