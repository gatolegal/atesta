package configuracao_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gatolegal/atesta/internal/configuracao"
)

func ambiente(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

// Risco: subir em produção com configuração de dev (http, sem segredo de
// origem, adaptadores em memória que perdem dados).
func TestCarregar(t *testing.T) {
	c, err := configuracao.Carregar(ambiente(nil))
	if err != nil {
		t.Errorf("padrões de dev deveriam bastar: %v", err)
	}
	if c.Endereco != "127.0.0.1" {
		t.Errorf("Endereco padrão = %q; o dev não pode ficar exposto na rede", c.Endereco)
	}

	_, err = configuracao.Carregar(ambiente(map[string]string{"ATESTA_ADAPTADORES": "aws", "ATESTA_URL_BASE": "https://atesta.app"}))
	if err == nil || !strings.Contains(err.Error(), "ATESTA_SEGREDO_ORIGEM") {
		t.Errorf("aws sem variáveis obrigatórias: erro = %v", err)
	}

	_, err = configuracao.Carregar(ambiente(map[string]string{
		"ATESTA_ADAPTADORES": "aws", "ATESTA_URL_BASE": "http://atesta.app",
		"ATESTA_TABELA": "t", "ATESTA_BUCKET": "b", "ATESTA_FILA_URL": "f", "ATESTA_SEGREDO_ORIGEM": "s",
	}))
	if err == nil {
		t.Error("produção com http deveria falhar")
	}

	if _, err := configuracao.Carregar(ambiente(map[string]string{"ATESTA_URL_BASE": "javascript:alert(1)"})); err == nil {
		t.Error("URL base inválida deveria falhar")
	}
}

// Risco: o token da IA vencer e a leitura parar sem ninguém ser avisado.
func TestTokenIAVencendo(t *testing.T) {
	agora := time.Date(2027, 3, 11, 10, 0, 0, 0, time.UTC)
	for vence, want := range map[string]bool{
		"2027-03-18": true, "2027-03-19": false, "2027-03-01": true, "18/03/2027": true, "nunca": false, "": false,
	} {
		if got := (configuracao.Config{IAToken: "t", IATokenVence: vence}).TokenIAVencendo(agora); got != want {
			t.Errorf("vence %q: %v; esperado %v", vence, got, want)
		}
	}
	if (configuracao.Config{IATokenVence: "2027-03-01"}).TokenIAVencendo(agora) {
		t.Error("sem token não há o que avisar")
	}
}

// Risco: token da IA e documento do consultado trafegarem sem criptografia.
func TestIAURL_SoHTTPS(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://api.cloudflare.com/client/v4": true, "http://127.0.0.1:9000": true,
		"http://api.cloudflare.com/client/v4": false, "http://127.0.0.1.exemplo.com": false, "api.cloudflare.com": false,
	} {
		if _, err := configuracao.Carregar(ambiente(map[string]string{"ATESTA_IA_URL": u})); (err == nil) != ok {
			t.Errorf("%s: erro = %v", u, err)
		}
	}
}
