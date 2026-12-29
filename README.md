# Atesta

> Certidões para advogados, sem fila. · [English version](README.en.md)

Para checar antecedentes e débitos de uma pessoa ou empresa, o advogado hoje entra em mais de dez
portais, digita os mesmos dados em cada um e baixa uma certidão por vez. No **Atesta**, ele informa o
CPF ou CNPJ uma vez, clica em **Emitir certidões** e recebe **um único e-mail com todas as certidões
anexadas**.

- **Sem senha:** login por link mágico enviado ao e-mail.
- **Acesso por convite:** o cadastro é fechado; o administrador cria as contas.
- **Mobile first:** funciona no celular e no computador; pode ser instalado como app (PWA).
- **Assíncrono:** o advogado pode fechar a tela; o e-mail chega quando os portais responderem.
- **Privacidade (LGPD):** as certidões são apagadas dos servidores logo após o envio; o documento do
  consultado expira do banco em 30 dias; nada vai para logs.

## Conectores

Cada portal é um conector que o advogado liga ou desliga em **Conectores**. A conta nasce sem
conectores ativos: no primeiro acesso, o **guia** (também no menu) explica como ativar e usar o
primeiro conector e leva direto à primeira emissão. Quando um portal novo é liberado, a tela **Emitir**
avisa até o advogado escolher entre configurá-lo e seguir sem ele.

| Portal | Certidão | Situação | Interação do advogado |
|---|---|---|---|
| TST | Certidão Negativa de Débitos Trabalhistas (CNDT) | ✅ disponível | Digitar o captcha do portal (1 campo) |
| TRT 2ª Região | Ações trabalhistas, processos eletrônicos (PJe) | ✅ disponível | Digitar o captcha do portal (1 campo) |
| TRT 2ª Região | Ações trabalhistas, processos físicos | ✅ disponível | Digitar o nome completo e emitir no site do tribunal, com o CPF/CNPJ já preenchido |
| CJF | Justiça Federal da 3ª Região (TRF3, SP e MS), cível e criminal | ✅ disponível | Colar o CPF/CNPJ e pedir no site do CJF, um tipo por vez |
| Receita/PGFN | Débitos federais e Dívida Ativa da União | ✅ disponível | Colar o CPF e a data de nascimento, ou o CNPJ, e emitir no site da Receita |
| Caixa | Regularidade do FGTS (CRF), só para empregador | ✅ disponível | Colar o CNPJ ou CPF, emitir no site da Caixa e salvar o PDF |
| Prefeitura de SP | Tributos mobiliários (ISS, taxas e ITBI); IPTU não, por ser por imóvel | ✅ disponível | Colar o CPF/CNPJ e digitar o captcha no site da Prefeitura |
| TJSP (SAJ) | Distribuição cível de 1º grau | ✅ disponível | O site abre com o modelo escolhido; colar nome, RG, CPF/CNPJ e e-mail |
| TJSP (SAJ) | Ações e execuções criminais de 1º grau | ✅ disponível | Igual à cível, mais nome da mãe e nascimento (pessoa física) |
| TJSP (eproc) | Cível e criminal de 1º grau, complemento obrigatório das do SAJ | 🧪 em teste | Entrar com gov.br prata ou ouro |
| Sefaz/PGE-SP | Certidão Única de Débitos do Estado de São Paulo | 🧪 em teste | Entrar com gov.br prata ou ouro; colar o CPF ou a raiz do CNPJ |
| RI Digital (ONR) | Pesquisa Nacional de Bens (imóveis); não vale como certidão | 🧪 em teste | Conta no site; **pago** pelo advogado, por estado |
| CNB (Busca CEP) | Escrituras e procurações desde 2006; não vale como certidão | 🧪 em teste | Certificado digital; **pago** pelo advogado, por consulta |
| CNIB | Indisponibilidade de bens | ❌ inviável | O site só mostra o CPF ou CNPJ do próprio titular |

A certidão do TRT2 vem do portal como página: o Atesta confere o documento pesquisado e gera o PDF com o
texto integral e o código de verificação. Ela não inclui processos físicos nem arquivados definitivamente.

O sistema de processos físicos do TRT2 não atende programas. Por isso, a tela do pedido abre o site do
tribunal com os dados preenchidos, e o PDF oficial baixa no aparelho do advogado. Ele não vai no e-mail, que
só traz o link para emitir; as outras certidões não esperam por essa etapa. O nome digitado vai direto do
navegador ao tribunal e o Atesta não o guarda.

A certidão unificada do CJF só aceita pedidos feitos no próprio site, e nem recebe dados pelo link. A tela do
pedido copia o CPF ou CNPJ, abre o CJF e mostra o passo a passo para a 3ª Região (TRF3 e Justiça Federal em SP
e MS). O CJF entrega a certidão ao advogado, por download e por e-mail (em até 6 horas), fora do e-mail do Atesta.

O site da Receita exige um captcha próprio e também não recebe dados pelo link. A tela do pedido copia o CPF ou
CNPJ e abre o site; se a IA leu a data de nascimento no documento, há um botão para copiá-la. A data fica só na
aba do navegador, e o PDF baixa no aparelho do advogado.

O site da Caixa barra programas e também não recebe dados pelo link: a tela do pedido copia o CNPJ ou CPF, abre o
site e mostra os passos. O certificado não tem download; o advogado o salva como PDF pela janela de impressão.

Os demais portais seguem o mesmo cartão de copiar e colar. A Prefeitura de SP barra programas e tem captcha. O
TJSP usa reCAPTCHA, mas aceita pelo link o modelo da certidão e o tipo de pessoa, que já vêm escolhidos. O eproc
e a Sefaz exigem o gov.br do advogado; o RI Digital e a Busca CEP exigem conta ou certificado e são pagos
diretamente por ele. Nenhuma senha nem pagamento passa pelo Atesta.

Na tela do pedido, cada certidão emitida pelo advogado ocupa uma linha com a situação: a emitir, site aberto ou
emitida. O Atesta não vê o site do órgão, então é o advogado quem marca "Já emiti". Isso fica só naquele navegador.

### Receita/PGFN: caminho pago

Para a fase de comercialização, a API oficial [Consulta CND](https://loja.serpro.gov.br/product/consultacnd), do
SERPRO, emite sem captcha e sem ação do advogado, e o PDF iria no e-mail do Atesta. Não está em uso.

- **Preço (22/12/2026):** R$ 0,8788 por consulta até 5.000 por mês, sem mensalidade nem franquia; o valor cai com
  o volume (R$ 0,8265 de 5.001 a 10.000). Exemplos: 100 consultas, R$ 87,88; 1.000, R$ 878,80.
- **Também cobra** quando a certidão não é emitida ou ainda está em processamento. Erros do serviço não são cobrados.
- **Contratação:** com e-CNPJ da empresa. Há um ambiente de demonstração gratuito.

## Leitura de documento com IA

Opcional: lê o CPF/CNPJ, o nome, o RG, o nome da mãe e a data de nascimento em RG, CNH, cartão CNPJ ou contrato
social. O número preenche a tela; o resto vira botão de copiar nos portais que pedem. Digitar continua sempre disponível, e a tela nem oferece o envio se a IA não estiver configurada.

- **Custo zero:** Cloudflare Workers AI no plano gratuito (10 mil neurons por dia). Acabou a cota, a API recusa
  em vez de cobrar, e o advogado digita.
- **Privacidade:** o arquivo só passa pela memória. A Cloudflare declara não guardar nem treinar com o conteúdo,
  mas pode processá-lo fora do Brasil; a tela avisa antes do envio.
- **A IA só sugere:** o CPF/CNPJ precisa ter dígitos válidos, e quem confirma é o advogado. O RG não tem como ser validado: confira.
- **Limites:** o PDF precisa ter os dados em texto ou em imagens JPEG, como a CNH digital (se não ler, envie uma foto); 4 MB por arquivo; 20 leituras por hora e 50 por dia por conta.

Para ligar, crie na Cloudflare um token só com permissão de Workers AI e validade de 90 dias. Em dev, defina
`ATESTA_IA_CONTA` e `ATESTA_IA_TOKEN`; em produção, rode `make trocar-token-ia` (também serve para renovar).
Alarmes por e-mail avisam 7 dias antes do vencimento e quando as leituras falham. `make testar-ia` mede a qualidade na API real, com documentos fictícios.

Os conectores são desenvolvidos **um por vez**, sempre pelo caminho que exige menos interação.

## Como funciona

```mermaid
flowchart LR
  A[Advogado<br/>celular/computador] -->|HTTPS| CF[CloudFront]
  CF --> W[Lambda web<br/>Go]
  W -->|captcha na hora| TST[Portais com captcha<br/>TST e TRT2]
  W --> DB[(DynamoDB)]
  W --> S3[(S3<br/>certidões temporárias)]
  W --> Q[[SQS]]
  Q --> T[Lambda trabalhador<br/>Go]
  T -->|demais portais em paralelo| P[Portais]
  T --> SES[SES] -->|1 e-mail com anexos| A
```

1. O advogado digita o CPF/CNPJ (com CNPJ alfanumérico) ou envia uma foto ou PDF do documento, que a IA lê; ele confere o número antes de emitir.
2. Os captchas aparecem um por vez, e a certidão é emitida na hora (a imagem vale 60 s). Um captcha
   errado só refaz aquele portal, e qualquer um pode ser pulado. Dá para retomar o pedido em até 24 horas.
3. Depois do último captcha, o pedido vai para a fila; o trabalhador consulta os demais portais em paralelo, com novas tentativas
   quando o portal está instável.
4. Um único e-mail sai com todas as certidões e um resumo do que falhou e por quê.

## Arquitetura

Site com diagramas, serviços públicos e privados, segurança e custos:
<https://gatolegal.github.io/atesta/> (fonte em `docs/arquitetura/`; publicado pelo workflow `pages`
a cada push na `main` que mude o site; prévia local: `cd docs/arquitetura && mkdocs serve`).

- **Go** (biblioteca padrão para HTTP, templates, criptografia, e-mail MIME e logs), DDD + Clean
  Architecture. Dependências externas: AWS SDK v2 e aws-lambda-go.
- **AWS sa-east-1** (dados no Brasil): Lambda arm64, Function URL atrás do CloudFront, DynamoDB
  on-demand com TTL, S3 com lifecycle, SQS + DLQ, SES, SSM Parameter Store, CloudWatch.
- **Terraform** para toda a infraestrutura; **GitHub Actions** com OIDC (sem chaves da AWS no GitHub).
- Princípios: 12-factor, SOLID, DRY, KISS, YAGNI; TDD focado em riscos de negócio.

```
cmd/web, cmd/trabalhador     executáveis (local e Lambda)
internal/dominio             CPF/CNPJ, consultado, pedido, certidão, advogado
internal/aplicacao           casos de uso e portas
internal/conectores/tst      conector da CNDT
internal/conectores/trt2     conector das ações trabalhistas do TRT2 (PJe)
internal/conectores/trt2fisico  processos físicos do TRT2, emitidos pelo advogado no site do tribunal
internal/conectores/cjf      Justiça Federal da 3ª Região, pedida pelo advogado no site do CJF
internal/conectores/receita  débitos federais, emitidos pelo advogado no site da Receita
internal/conectores/fgts     regularidade do FGTS, emitida pelo advogado no site da Caixa
internal/conectores/prefeiturasp  tributos mobiliários, emitidos pelo advogado no site da Prefeitura de SP
internal/conectores/tjsp     cível, criminal e eproc de 1º grau, pedidos pelo advogado nos sites do TJSP
internal/conectores/sideb    débitos estaduais, emitidos pelo advogado no site da Sefaz-SP
internal/conectores/onr      pesquisa de imóveis, paga pelo advogado no RI Digital
internal/conectores/buscacep escrituras e procurações, pagas pelo advogado na Busca CEP
internal/conectores/pdf      PDF de texto, para portais que devolvem a certidão como página
internal/infra               AWS, IA (Cloudflare), memória, e-mail MIME, adaptador Lambda
internal/web                 páginas, CSS e JS sem framework
infra/bootstrap, infra/prod  Terraform
```

## Rodando localmente

Requisitos: Go 1.27+. Para `make verificar`, também Docker e Terraform.

```bash
make dev        # http://localhost:8080 com dados em memória; conta: dev@atesta.local
make dev EMAIL_DEV=voce@exemplo.com.br
```

Os e-mails (link de acesso e certidões) são gravados em `tmp/emails/*.eml` e também aparecem no log.
A emissão consulta os portais reais (TST e TRT2).

```bash
make testar             # testes unitários
make testar-integracao  # adaptadores AWS contra o DynamoDB Local
make verificar          # tudo que roda antes de cada push
```

## Configuração

| Variável | Padrão | Uso |
|---|---|---|
| `ATESTA_URL_BASE` | `http://localhost:8080` | URL pública (links e proteção CSRF) |
| `ATESTA_PORTA` | `8080` | Porta local |
| `ATESTA_ENDERECO` | `127.0.0.1` | Interface local; use `0.0.0.0` só para testar no celular pela rede |
| `ATESTA_ADAPTADORES` | `memoria` | `memoria` (dev) ou `aws` |
| `ATESTA_EMAIL_REMETENTE` | `Atesta <nao-responda@atesta.local>` | Remetente dos e-mails |
| `ATESTA_DIRETORIO_EMAILS` | `tmp/emails` | Onde gravar os `.eml` em dev |
| `ATESTA_TABELA`, `ATESTA_BUCKET`, `ATESTA_FILA_URL` | — | Recursos AWS (produção) |
| `ATESTA_SEGREDO_ORIGEM` | — | Cabeçalho secreto do CloudFront (produção) |
| `ATESTA_SSM_PREFIXO` | — | Lê os parâmetros acima do SSM (produção) |
| `ATESTA_TST_URL` | portal oficial | Base do portal da CNDT |
| `ATESTA_TRT2_URL` | portal oficial | Base do portal de certidões do TRT2 |
| `ATESTA_TRT2_FISICO_URL` | portal oficial | Base do site de processos físicos do TRT2 |
| `ATESTA_CJF_URL` | portal oficial | Base do site da certidão unificada do CJF |
| `ATESTA_RECEITA_URL` | portal oficial | Base do site de serviços da Receita Federal |
| `ATESTA_FGTS_URL` | portal oficial | Base do site de consulta do CRF, da Caixa |
| `ATESTA_PREFEITURA_SP_URL` | portal oficial | Base do site de certidões da Prefeitura de São Paulo |
| `ATESTA_TJSP_SAJ_URL` | portal oficial | Base do e-SAJ, do TJSP |
| `ATESTA_TJSP_EPROC_URL` | portal oficial | Base do site de certidões do eproc, do TJSP |
| `ATESTA_SIDEB_URL` | portal oficial | Base do SIDEB, da Sefaz-SP |
| `ATESTA_ONR_URL` | portal oficial | Base do RI Digital, do ONR |
| `ATESTA_BUSCA_CEP_URL` | portal oficial | Base da Busca CEP, do Colégio Notarial |
| `ATESTA_IA_CONTA`, `ATESTA_IA_TOKEN` | — | Conta e token da Cloudflare; sem eles, a leitura de documento fica desligada |
| `ATESTA_IA_TOKEN_VENCE` | — | Validade do token (AAAA-MM-DD); gravada pelo `make trocar-token-ia` |
| `ATESTA_IA_MODELO` | `@cf/google/gemma-4-26b-a4b-it` | Modelo com visão |
| `ATESTA_IA_URL` | API da Cloudflare | Base da API de IA |
| `ATESTA_NIVEL_LOG` | `INFO` | `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `ATESTA_ADVOGADOS_DEV` | — | Só em dev: e-mails (separados por vírgula) cadastrados ao subir |

## Deploy

1. **Uma vez**, com o profile da conta do Atesta: `AWS_PROFILE=atesta terraform -chdir=infra/bootstrap init && AWS_PROFILE=atesta terraform -chdir=infra/bootstrap apply -var conta_aws=<id da conta>`
   (cria o bucket do state e a role OIDC do GitHub). A variável `conta_aws` é uma trava: o Terraform
   recusa rodar se as credenciais forem de outra conta. A role do GitHub só aceita o `sub` OIDC imutável
   do repositório (com os IDs do dono e do repo, variável `sub_oidc_repositorio`): se o repositório for
   transferido ou recriado, confira o valor com
   `gh api repos/<dono>/<repo>/actions/oidc/customization/sub --jq .sub_claim_prefix`.
2. No GitHub, crie o environment `prod` com aprovação obrigatória e as variáveis `AWS_CONTA`, `AWS_ROLE_DEPLOY`,
   `TF_STATE_BUCKET`, `EMAIL_REMETENTE`, `EMAIL_ALERTAS` e, opcional, `EMAIL_DMARC`.
3. A cada push na `main` com CI verde que mude algo que vai para produção (`cmd/`, `internal/` sem
   testes, `go.mod`/`go.sum`, `Makefile`, `infra/prod/` ou `deploy.yml`), o CI chama o workflow `deploy`:
   depois da aprovação, `terraform plan` e `apply`. Docs, testes, CI e bootstrap não pedem aprovação;
   para forçar um deploy, rode o `deploy` à mão (Actions → deploy → Run workflow).
4. Cadastre no DNS do domínio do remetente os registros da saída `dns_email`
   (`terraform -chdir=infra/prod output dns_email`): 3 CNAMEs de DKIM, MX e SPF do MAIL FROM
   (`envio.<domínio>`) e DMARC (começa em `p=none`; os relatórios vão para a variável opcional `EMAIL_DMARC`, padrão `EMAIL_ALERTAS`, que deve
   estar no domínio do remetente ou num domínio que publique a autorização `_report._dmarc`; o plan avisa se não estiver). Confira os primeiros relatórios e, limpos, suba para `p=quarantine`. O SES verifica o domínio sozinho. Confirme também a assinatura de alertas (SNS).
5. Peça a saída do sandbox do SES no console e aguarde a aprovação antes de usar o sistema; confira com
   `AWS_PROFILE=atesta aws sesv2 get-account --region sa-east-1 --query ProductionAccessEnabled` (tem de
   ser `true`; a região é a da variável `regiao`, padrão `sa-east-1`). Até lá nenhum e-mail sai:
   a permissão de envio das Lambdas cobre só a identidade do domínio, e no sandbox o SES responde
   `AccessDenied` (ver `infra/prod/email.tf`).
6. Cadastre cada advogado (cadastro fechado), com suas credenciais AWS:
   `make cadastrar EMAIL=ana@escritorio.com.br`. A conta nasce sem conectores ativos; no primeiro acesso,
   um guia explica cada passo e ativa o primeiro conector.
7. Domínio próprio (opcional), em duas etapas porque o DNS fica fora da AWS:
   1. Reaplique o `infra/bootstrap` (passo 1) se ele for anterior às permissões do ACM; o deploy não o
      aplica. Crie a variável `DOMINIO_APP` no environment (ex.: `atesta.gatolegal.com.br`) e rode o
      deploy; ele pede o certificado (ACM, us-east-1). Publique no DNS os dois registros da saída
      `dns_app` (`terraform -chdir=infra/prod output dns_app`): `validacao` e `dominio` (CNAME para o
      CloudFront, que responde 403 até a etapa 2). Espere o certificado ficar `ISSUED`.
   2. Crie `DOMINIO_APP_ATIVO=true` e rode o deploy: o CloudFront passa a atender o domínio e os links do
      e-mail passam a usá-lo. Confira: peça um link de acesso e veja se ele aponta para o domínio novo.
      O endereço `*.cloudfront.net` continua respondendo (com o certificado padrão do CloudFront).

`EMAIL_REMETENTE` é um endereço simples, ex.: `nao-responda@atesta.gatolegal.com.br`; o domínio depois do
`@` vira a identidade do SES (DKIM 2048 bits, SPF e DMARC alinhados). Conta nova fica no sandbox do SES
(só entrega para endereços verificados); por isso o passo 5.

## Custos estimados

Até cerca de 1.000 pedidos/mês, **menos de US$ 2/mês** (os serviços cabem no free tier permanente;
pagam-se SES por uso e o domínio). Opcionais pagos: AWS WAF (~US$ 6/mês) e agregadores de certidões
para portais com captcha difícil.

## Segurança

Link mágico de uso único (só o hash é guardado), sessão em cookie `__Host-` HttpOnly/Secure/SameSite,
proteção CSRF por `Sec-Fetch-Site`/`Origin`, CSP restritiva, cadastro fechado, limitação de envio de
links e de consultas aos portais (60/hora por advogado em cada portal, com alarme quando atingido), acesso
direto à Lambda bloqueado, IAM de menor privilégio por função, criptografia em repouso e só TLS.
Vulnerabilidades: abra uma issue privada (Security → Report a vulnerability).

## Licença

Ainda não definida. Todos os direitos reservados até a definição do modelo comercial.
