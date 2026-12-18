#!/usr/bin/env bash
# Guarda ou troca, em produção, o token da IA que lê documentos (Cloudflare).
# O token é digitado sem aparecer na tela e nunca vai para a linha de comando
# (onde outros processos o veriam): segue pela entrada padrão até o SSM.
set -euo pipefail

export AWS_PROFILE=${AWS_PROFILE:-atesta} AWS_REGION=${AWS_REGION:-sa-east-1}
PREFIXO=/atesta/prod
FUNCAO=atesta-web
API=https://api.cloudflare.com/client/v4
MODELO=@cf/google/gemma-4-26b-a4b-it # o padrão de internal/configuracao

falhar() { echo "ERRO: $*" >&2; exit 1; }
for p in jq curl aws; do command -v "$p" >/dev/null || falhar "instale $p"; done

# Antes de pedir o token: confirma que a credencial é a da conta do Atesta.
aws lambda get-function-configuration --function-name "$FUNCAO" --query FunctionName --output text >/dev/null ||
  falhar "sem acesso à função $FUNCAO com o profile $AWS_PROFILE (rode: aws sso login --profile $AWS_PROFILE)"

read -rp "Account ID da Cloudflare: " conta
[[ $conta =~ ^[0-9a-f]{32}$ ]] || falhar "o Account ID tem 32 caracteres (0-9, a-f)"
read -rsp "Token (não aparece na tela): " token; echo
[[ $token =~ ^[A-Za-z0-9_-]{20,}$ ]] || falhar "token em formato inesperado"

consultar() { printf 'header = "Authorization: Bearer %s"\n' "$token" | curl -sS -m 30 --config - "$API$1" "${@:2}"; }

ativo() { [[ $(jq -r '.result.status // empty' <<<"$dados") == active ]]; }
# Há dois tipos de token, o do usuário e o da conta, cada um com a sua rota.
dados=$(consultar /user/tokens/verify)
ativo || dados=$(consultar "/accounts/$conta/tokens/verify")
ativo || falhar "a Cloudflare não reconhece este token como ativo; nada foi alterado"
# Só uma chamada ao modelo prova a permissão de uso. Gasta uns poucos neurons.
status=$(consultar "/accounts/$conta/ai/v1/chat/completions" -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' \
  -d "{\"model\":\"$MODELO\",\"max_completion_tokens\":1,\"messages\":[{\"role\":\"user\",\"content\":\"oi\"}]}")
case $status in
  200) ;;
  429) echo "Atenção: a cota gratuita de hoje acabou ou a Cloudflare está sem capacidade; o token é aceito." ;;
  *) falhar "o token não consegue usar o Workers AI desta conta (HTTP $status); nada foi alterado" ;;
esac

vence=$(jq -r '.result.expires_on // empty | .[:10]' <<<"$dados")
[[ -n $vence ]] || { vence=nunca; echo "Atenção: token sem validade. Recomendamos 90 dias."; }

gravar() { # nome tipo; valor pela entrada padrão
  jq -Rs --arg n "$PREFIXO/$1" --arg t "$2" '{Name: $n, Type: $t, Value: ., Overwrite: true}' |
    aws ssm put-parameter --cli-input-json file:///dev/stdin --output text >/dev/null ||
    falhar "não gravou $PREFIXO/$1; os anteriores podem já ter mudado. Rode de novo: repetir é seguro"
}
# O token vai por último: se algo falhar antes, o antigo continua valendo.
printf %s "$conta" | gravar ia_conta String
printf %s "$vence" | gravar ia_token_vence String
printf %s "$token" | gravar ia_token SecureString

# A configuração é lida na partida: mudar a descrição recicla as instâncias.
aws lambda update-function-configuration --function-name "$FUNCAO" \
  --description "Token da IA trocado em $(date +%F), vence em $vence" --output text >/dev/null
aws lambda wait function-updated-v2 --function-name "$FUNCAO"

echo "Pronto: leitura de documento ligada em produção. Validade do token: $vence."
echo "Se era uma troca, apague o token antigo na Cloudflare."
