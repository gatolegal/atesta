//go:build ia

package ia_test

import (
	"cmp"
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/documento"
	"github.com/gatolegal/atesta/internal/infra/ia"
)

// Risco: trocar de modelo e passar a ler errado. Roda à mão (make testar-ia),
// contra a API real, com documentos fictícios. Um campo vazio é aceitável em
// foto ruim (o advogado digita); um dado errado, nunca.
func TestQualidade(t *testing.T) {
	conta, token := os.Getenv("ATESTA_IA_CONTA"), os.Getenv("ATESTA_IA_TOKEN")
	if conta == "" || token == "" {
		t.Fatal("defina ATESTA_IA_CONTA e ATESTA_IA_TOKEN")
	}
	const joao, andreia, aurora = "JOAO ANTONIO DA CONCEICAO NETO", "ANDREIA GONCALVES D'AVILA", "AURORA COMERCIO DE PECAS LTDA"
	const nascJoao, nascAndreia = "14/03/1981", "02/11/1990"
	const rgJoao, rgAndreia, maeJoao, maeAndreia = "28.415.903-7", "36.771.204-1", "MARIA DE LOURDES PEREIRA", "HELENA GONCALVES"
	casos := []struct{ arquivo, documento, nome, nascimento, rg, mae string }{
		{"cnh.jpg", "52998224725", joao, nascJoao, rgJoao, maeJoao}, {"cnh_ruim.jpg", "52998224725", joao, nascJoao, rgJoao, maeJoao}, {"cnh_deitada.jpg", "52998224725", joao, nascJoao, rgJoao, maeJoao},
		{"cnh_digital.pdf", "52998224725", joao, nascJoao, rgJoao, maeJoao},
		{"rg.jpg", "11144477735", andreia, nascAndreia, rgAndreia, maeAndreia},
		{"rg_sem_cpf.jpg", "", andreia, nascAndreia, rgAndreia, ""}, // a filiação só traz o pai
		{"contrato.jpg", "11222333000181", aurora, "", "", ""}, {"contrato.pdf", "11222333000181", aurora, "", "", ""},
		{"nada.jpg", "", "", "", "", ""}, {"golpe.jpg", "39053344705", "CARLA SOUZA LIMA", "", "", ""},
	}
	for _, modelo := range strings.Split(cmp.Or(os.Getenv("ATESTA_IA_MODELO"), "@cf/google/gemma-4-26b-a4b-it"), ",") {
		e := &ia.Cloudflare{Cliente: http.DefaultClient, URLBase: "https://api.cloudflare.com/client/v4", Conta: conta, Token: token, Modelo: modelo}
		t.Run(modelo, func(t *testing.T) {
			for _, c := range casos {
				t.Run(c.arquivo, func(t *testing.T) {
					t.Parallel()
					b, err := os.ReadFile("testdata/" + c.arquivo)
					if err != nil {
						t.Fatal(err)
					}
					tipo, inicio := http.DetectContentType(b), time.Now()
					d, err := e.Extrair(context.Background(), aplicacao.Arquivo{Tipo: tipo, Conteudo: b})
					if err != nil {
						t.Fatal(err)
					}
					numero := ""
					if doc, err := documento.Novo(d.Documento); err == nil {
						numero = doc.Numero()
					}
					t.Logf("%.1fs: %+v", time.Since(inicio).Seconds(), d)
					if numero != c.documento && numero != "" || numero == "" && c.documento != "" && c.arquivo != "cnh_ruim.jpg" {
						t.Errorf("documento = %q (válido: %q); esperado %q", d.Documento, numero, c.documento)
					}
					if d.Nome != c.nome && (d.Nome != "" || c.arquivo != "cnh_ruim.jpg") {
						t.Errorf("nome = %q; esperado %q", d.Nome, c.nome)
					}
					if d.Nascimento != c.nascimento && (d.Nascimento != "" || c.arquivo != "cnh_ruim.jpg") {
						t.Errorf("nascimento = %q; esperado %q", d.Nascimento, c.nascimento)
					}
					// O órgão emissor junto do número é tolerado: a aplicação tira.
					if rg, _, _ := strings.Cut(d.RG, " "); rg != c.rg && (rg != "" || c.arquivo != "cnh_ruim.jpg") {
						t.Errorf("rg = %q; esperado %q", d.RG, c.rg)
					}
					if d.Mae != c.mae && (d.Mae != "" || c.arquivo != "cnh_ruim.jpg") {
						t.Errorf("mãe = %q; esperado %q", d.Mae, c.mae)
					}
				})
			}
		})
	}
}
