// Package configuracao lê a configuração do ambiente (12-factor, fator III).
package configuracao

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
)

// Config reúne tudo que muda entre ambientes. Nada disso fica no código.
type Config struct {
	URLBase         string // URL pública (links do e-mail, origem confiável do CSRF)
	Porta           string
	Endereco        string // interface local; 127.0.0.1 evita expor o dev na rede
	Adaptadores     string // "memoria" (dev) ou "aws"
	EmailRemetente  string
	DiretorioEmails string // só memoria: onde gravar os .eml
	Tabela          string // só aws
	Bucket          string // só aws
	FilaURL         string // só aws
	SegredoOrigem   string // cabeçalho secreto do CloudFront (só aws)
	TSTURL          string
	TRT2URL         string
	TRT2FisicoURL   string
	CJFURL          string
	ReceitaURL      string
	FGTSURL         string
	PrefeituraSPURL string
	TJSPSAJURL      string
	TJSPEprocURL    string
	SIDEBURL        string
	ONRURL          string
	BuscaCEPURL     string
	IAConta         string // Cloudflare; sem conta e token, a tela não oferece o envio de documento
	IAToken         string
	IATokenVence    string // AAAA-MM-DD; vazio ou "nunca" = sem aviso
	IAModelo        string
	IAURL           string
	NivelLog        slog.Level
	AdvogadosDev    []string // só memoria: e-mails cadastrados ao subir (cadastro é fechado)
}

// AntecedenciaAviso é quanto antes do vencimento o operador é avisado.
const AntecedenciaAviso = 7 * 24 * time.Hour

// TokenIAVencendo diz se o token da IA venceu ou vence em até 7 dias. Data
// ilegível conta como vencendo: melhor um aviso a mais que a falta dele.
func (c Config) TokenIAVencendo(agora time.Time) bool {
	if c.IAToken == "" || c.IATokenVence == "" || c.IATokenVence == "nunca" {
		return false
	}
	vence, err := time.Parse(time.DateOnly, c.IATokenVence)
	return err != nil || !agora.Before(vence.Add(-AntecedenciaAviso))
}

// Carregar lê as variáveis ATESTA_*. getenv é os.Getenv (injetável nos testes).
func Carregar(getenv func(string) string) (Config, error) {
	ler := func(nome, padrao string) string {
		if v := strings.TrimSpace(getenv("ATESTA_" + nome)); v != "" {
			return v
		}
		return padrao
	}
	c := Config{
		URLBase:         strings.TrimRight(ler("URL_BASE", "http://localhost:8080"), "/"),
		Porta:           ler("PORTA", "8080"),
		Endereco:        ler("ENDERECO", "127.0.0.1"),
		Adaptadores:     ler("ADAPTADORES", "memoria"),
		EmailRemetente:  ler("EMAIL_REMETENTE", "Atesta <nao-responda@atesta.local>"),
		DiretorioEmails: ler("DIRETORIO_EMAILS", "tmp/emails"),
		Tabela:          ler("TABELA", ""),
		Bucket:          ler("BUCKET", ""),
		FilaURL:         ler("FILA_URL", ""),
		SegredoOrigem:   ler("SEGREDO_ORIGEM", ""),
		TSTURL:          ler("TST_URL", "https://cndt-certidao.tst.jus.br"),
		TRT2URL:         ler("TRT2_URL", "https://pje.trt2.jus.br"),
		TRT2FisicoURL:   ler("TRT2_FISICO_URL", "https://aplicacoes10.trt2.jus.br"),
		CJFURL:          ler("CJF_URL", "https://certidao-unificada.cjf.jus.br"),
		ReceitaURL:      ler("RECEITA_URL", "https://servicos.receitafederal.gov.br"),
		FGTSURL:         ler("FGTS_URL", "https://consulta-crf.caixa.gov.br"),
		PrefeituraSPURL: ler("PREFEITURA_SP_URL", "https://duc.prefeitura.sp.gov.br"),
		TJSPSAJURL:      ler("TJSP_SAJ_URL", "https://esaj.tjsp.jus.br"),
		TJSPEprocURL:    ler("TJSP_EPROC_URL", "https://certidoes.tjsp.jus.br"),
		SIDEBURL:        ler("SIDEB_URL", "https://www4.fazenda.sp.gov.br"),
		ONRURL:          ler("ONR_URL", "https://www.ridigital.org.br"),
		BuscaCEPURL:     ler("BUSCA_CEP_URL", "https://www.buscacep.org.br"),
		IAConta:         ler("IA_CONTA", ""),
		IAToken:         ler("IA_TOKEN", ""),
		IATokenVence:    ler("IA_TOKEN_VENCE", ""),
		IAModelo:        ler("IA_MODELO", "@cf/google/gemma-4-26b-a4b-it"),
		IAURL:           ler("IA_URL", "https://api.cloudflare.com/client/v4"),
	}
	for _, e := range strings.Split(ler("ADVOGADOS_DEV", ""), ",") {
		if e = strings.TrimSpace(e); e != "" {
			c.AdvogadosDev = append(c.AdvogadosDev, e)
		}
	}
	if err := c.NivelLog.UnmarshalText([]byte(ler("NIVEL_LOG", "INFO"))); err != nil {
		return c, fmt.Errorf("ATESTA_NIVEL_LOG: %w", err)
	}

	u, err := url.Parse(c.URLBase)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return c, errors.New("ATESTA_URL_BASE deve ser uma URL http(s) absoluta")
	}
	// O token da IA e o documento vão para esta URL: só com TLS, menos em testes locais.
	if ia, err := url.Parse(c.IAURL); err != nil || ia.Host == "" || ia.Scheme != "https" && (ia.Scheme != "http" || ia.Hostname() != "127.0.0.1") {
		return c, errors.New("ATESTA_IA_URL deve usar https")
	}
	switch c.Adaptadores {
	case "memoria":
	case "aws":
		var faltando []string
		for nome, valor := range map[string]string{"TABELA": c.Tabela, "BUCKET": c.Bucket, "FILA_URL": c.FilaURL, "SEGREDO_ORIGEM": c.SegredoOrigem} {
			if valor == "" {
				faltando = append(faltando, "ATESTA_"+nome)
			}
		}
		if len(faltando) > 0 {
			return c, fmt.Errorf("variáveis obrigatórias com adaptadores aws: %s", strings.Join(faltando, ", "))
		}
		if u.Scheme != "https" {
			return c, errors.New("ATESTA_URL_BASE deve usar https em produção")
		}
	default:
		return c, fmt.Errorf("ATESTA_ADAPTADORES inválido: %q (use memoria ou aws)", c.Adaptadores)
	}
	return c, nil
}
