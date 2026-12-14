package aws

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Risco: versão do pedido (trava otimista) corrompida ou fora da faixa de int
// virar outro número por truncamento e deixar uma gravação concorrente passar
// por cima de outra. O pedido tem de ser recusado como corrompido.
func TestLerPedido_VersaoInvalidaRecusada(t *testing.T) {
	dados := &types.AttributeValueMemberS{Value: `{"id":"P1","advogadoId":"A1","documento":"52998224725"}`}
	casos := map[string]av{
		"ausente":       nil,
		"malformada":    &types.AttributeValueMemberN{Value: "1.5"},
		"fora da faixa": &types.AttributeValueMemberN{Value: "99999999999999999999"},
	}
	for nome, versao := range casos {
		t.Run(nome, func(t *testing.T) {
			item := map[string]av{"dados": dados}
			if versao != nil {
				item["versao"] = versao
			}
			if p, err := lerPedido(item); err == nil {
				t.Fatalf("aceitou versão %s: %+v", nome, p.Versao)
			}
		})
	}

	item := map[string]av{"dados": dados, "versao": &types.AttributeValueMemberN{Value: "7"}}
	p, err := lerPedido(item)
	if err != nil || p.Versao != 7 {
		t.Fatalf("versão válida: %v, %v", p, err)
	}
}
