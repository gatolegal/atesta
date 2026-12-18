// Package advogado modela o usuário da plataforma.
package advogado

import (
	"errors"
	"net/mail"
	"slices"
	"strings"
	"time"
)

// ErrEmailInvalido indica um endereço que não pode receber links nem certidões.
var ErrEmailInvalido = errors.New("e-mail inválido")

// Advogado é a raiz do agregado de perfil: identidade (e-mail) e conectores ativos.
type Advogado struct {
	ID               string
	Email            string
	ConectoresAtivos []string
	ConectoresVistos []string // já apresentados ao advogado, ativos ou não
	CriadoEm         time.Time
	Versao           int // trava otimista no repositório
}

// Novo cria o perfil com o e-mail normalizado e os conectores iniciais.
func Novo(id, email string, conectores []string, agora time.Time) (Advogado, error) {
	normalizado, err := NormalizarEmail(email)
	if err != nil {
		return Advogado{}, err
	}
	a := Advogado{ID: id, Email: normalizado, CriadoEm: agora}
	a.DefinirConectores(conectores)
	return a, nil
}

// NormalizarEmail aceita só o endereço puro (sem nome de exibição), em minúsculas.
func NormalizarEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	if email == "" || len(email) > 254 {
		return "", ErrEmailInvalido
	}
	endereco, err := mail.ParseAddress(email)
	if err != nil || endereco.Name != "" || endereco.Address != email || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		return "", ErrEmailInvalido
	}
	return strings.ToLower(endereco.Address), nil
}

// DefinirConectores substitui a seleção (sem duplicados, ordem estável).
func (a *Advogado) DefinirConectores(codigos []string) {
	a.ConectoresAtivos = normalizar(codigos)
}

// MarcarVistos registra os conectores já apresentados: não são mais novidade.
func (a *Advogado) MarcarVistos(codigos []string) {
	a.ConectoresVistos = normalizar(slices.Concat(a.ConectoresVistos, codigos))
}

// Conhece diz se o conector já foi apresentado ou está em uso (contas antigas
// não têm a lista de vistos).
func (a Advogado) Conhece(codigo string) bool {
	return slices.Contains(a.ConectoresVistos, codigo) || slices.Contains(a.ConectoresAtivos, codigo)
}

func normalizar(codigos []string) []string {
	lista := slices.Clone(codigos)
	slices.Sort(lista)
	return slices.Compact(lista)
}
