# Arquitetura e acesso

## Diagramas

Clique em um diagrama para abrir em tela cheia e dar zoom, ou use **Abrir em nova aba**.
{ .screen-only }

### Em produção: quem fala com quem

```mermaid
flowchart TB
  adv(["Navegador do advogado"])

  subgraph pub["PÚBLICO"]
    cdn["CloudFront<br/>domínio próprio, HTTPS"]
  end

  subgraph priv["PRIVADO (conta AWS)"]
    web["Lambda web<br/>páginas e captcha"]
    fila[["Fila SQS<br/>+ fila de erros"]]
    trab["Lambda trabalhador"]
    db[("DynamoDB<br/>contas, sessões, pedidos")]
    s3[("S3<br/>PDFs até o envio")]
    ses["SES<br/>envio de e-mail"]
  end

  subgraph ext["TERCEIROS"]
    ia["IA de leitura<br/>de documentos"]
    tst["Portais com captcha<br/>(TST e TRT2)"]
    outros["Outros portais<br/>(próximos conectores)"]
    fisico["Sites em que o advogado<br/>emite (Receita, CJF, TJSP,<br/>Caixa Econômica Federal...)"]
    caixa(["Caixa de e-mail<br/>do advogado"])
  end

  adv -->|HTTPS| cdn
  adv -->|emite direto, PDF no aparelho| fisico
  cdn -->|HTTPS + cabeçalho secreto| web
  web --> db
  web -->|PDF emitido| s3
  web -->|captcha e emissão na hora| tst
  web -->|foto ou PDF, opcional| ia
  web -->|pedido| fila
  fila --> trab
  trab --> db
  trab -->|lê e apaga| s3
  trab -.->|sem captcha| outros
  web -->|link de acesso| ses
  trab -->|certidões| ses
  ses --> caixa
```

### Deploy e configuração

```mermaid
flowchart LR
  push(["Push na main"]) --> ci["CI: testes, scanners,<br/>Terraform validate"]
  ci --> mud{"Mudou algo<br/>de produção?"}
  mud -->|não| fim(["Sem deploy"])
  mud -->|sim| apr["Aprovação manual<br/>(environment prod)"]
  apr --> oidc["OIDC: credencial<br/>temporária na AWS"]
  oidc --> tf["Terraform plan + apply"]
  tf --> aws["Lambdas, CloudFront,<br/>DynamoDB, S3, SQS, SES"]
  ssm[("SSM Parameter Store<br/>URL e segredo de origem")] -.lido na partida.-> aws
```

O que conta como "algo de produção": código da aplicação (sem os testes), dependências Go, `Makefile`,
o Terraform de produção e o próprio workflow de deploy. Documentação, testes e CI passam pelo CI sem
pedir deploy. Um deploy manual continua possível.

### Emissão de uma certidão

```mermaid
sequenceDiagram
  autonumber
  actor A as Advogado
  participant W as Lambda web
  participant T as Portal com captcha
  participant Q as Fila SQS
  participant R as Lambda trabalhador
  participant E as SES
  A->>W: CPF/CNPJ
  W->>W: grava o pedido
  loop um captcha por portal
    W->>T: pede um captcha
    W-->>A: mostra o captcha (imagem e áudio)
    A->>W: resposta, ou "pular"
    W->>T: emite a certidão (na hora)
    Note over A,W: captcha errado: só ele se repete
  end
  W->>Q: publica o pedido
  W-->>A: "você receberá no e-mail"
  Q->>R: entrega a mensagem
  R->>R: roda os conectores sem captcha, com novas tentativas
  R->>E: um e-mail com todos os PDFs e o resumo
```

Portais com captcha são consultados na hora, porque o captcha expira em segundos; o resto é assíncrono.
Um pedido parado em um captcha pode ser retomado por 24 horas; depois expira, sem envio.
Depois do envio, o trabalhador apaga os PDFs; uma regra do bucket apaga em 3 dias o que sobrar.
Mensagens que falham 5 vezes vão para a fila de erros, que dispara um alarme.

## Serviços públicos e privados

**Público** é o que responde na internet sem credenciais da AWS. **Privado** é o que não tem endereço na
internet (*rede*) ou que tem, mas só aceita quem tem credencial (*só com credencial*).

| Serviço | Serviço na nuvem | Acesso | Quem chega nele |
|---|---|---|---|
| Site do Atesta | CloudFront | **Público** | Qualquer navegador; páginas internas exigem sessão |
| Aplicação web | Lambda + Function URL | **Privado** (só com credencial) | Só o CloudFront: a aplicação recusa pedidos sem o cabeçalho secreto de origem |
| Trabalhador | Lambda | **Privado** (rede) | Só a fila (gatilho interno) |
| Fila de pedidos e fila de erros | SQS | **Privado** (só com credencial) | As duas Lambdas, pela role de cada uma |
| Banco de dados | DynamoDB | **Privado** (só com credencial) | As duas Lambdas e o comando de cadastro do operador |
| Arquivos (PDFs) | S3 | **Privado** (só com credencial) | As duas Lambdas; acesso público bloqueado no bucket |
| Envio de e-mail | SES | **Privado** (só com credencial) | As duas Lambdas, só pelo remetente do domínio |
| Configuração e segredos | SSM Parameter Store | **Privado** (só com credencial) | As Lambdas, na partida |
| Alertas | SNS + CloudWatch | **Privado** (só com credencial) | Alarmes; avisos vão por e-mail ao operador |
| Estado do Terraform | S3 | **Privado** (só com credencial) | O deploy (role OIDC) e o operador |

### O que a aplicação expõe

| Rota | Sem login? | Para quê |
|---|---|---|
| `/entrar` | Sim | Pedir o link de acesso (mesma resposta para qualquer e-mail, com limite por e-mail e por IP) |
| `/entrar/confirmar` | Sim | Página do link; só o clique em **Entrar** (POST) consome o link |
| `/estaticos/*`, `/saude` | Sim | CSS, JS, imagens; verificação de saúde. A versão dos arquivos vai no caminho: a atual fica em cache por um ano, e outra versão é servida sem cache |
| `/emitir`, `/emitir/documento`, `/pedidos`, `/conectores`, `/conectores/novidades`, `/guia` | Não | Uso do advogado; cada um só vê os próprios pedidos |

## Dependências externas

| Dependência | Quem chama | Observação |
|---|---|---|
| Portal da CNDT (TST) | Lambda web | API pública sem login; exige captcha resolvido pelo advogado |
| Portal de certidões do TRT2 (PJe) | Lambda web | API pública sem login; exige captcha resolvido pelo advogado. Devolve uma página, e o Atesta gera o PDF |
| Site do TRT2 (processos físicos) | Navegador do advogado | Recusa programas: o Atesta só monta o formulário com o documento. O PDF não passa pelos nossos servidores, o nome vai direto do navegador e o e-mail traz só o link |
| Site do CJF (Justiça Federal da 3ª Região) | Navegador do advogado | Só aceita pedidos feitos no próprio site: o Atesta copia o documento, abre o link (sem dados) e mostra o passo a passo. O CJF entrega a certidão direto ao advogado |
| Site da Receita Federal (débitos federais, com a PGFN) | Navegador do advogado | Exige captcha próprio: o Atesta copia o documento, abre o link (sem dados) e mostra o passo a passo. O PDF baixa no aparelho do advogado |
| Site da Caixa (regularidade do FGTS) | Navegador do advogado | Barra programas: o Atesta copia o documento, abre o link (sem dados) e mostra o passo a passo. O advogado salva o certificado como PDF |
| Site da Prefeitura de SP (tributos mobiliários) | Navegador do advogado | Barra programas e tem captcha: copiar e colar, com o passo a passo |
| Sites do TJSP (SAJ e eproc) | Navegador do advogado | O SAJ exige reCAPTCHA; o link leva só o modelo da certidão e o tipo de pessoa. O eproc exige o gov.br do advogado |
| Site da Sefaz-SP (débitos estaduais, com a PGE) | Navegador do advogado | Exige o gov.br do advogado: o Atesta copia o CPF ou a raiz do CNPJ e abre o link (sem dados) |
| RI Digital e Busca CEP (imóveis; escrituras e procurações) | Navegador do advogado | Login e pagamento do próprio advogado, no site; nada disso passa pelo Atesta |
| IA de leitura de documentos (Cloudflare Workers AI) | Lambda web | Opcional. Recebe o arquivo enviado pelo advogado e devolve CPF/CNPJ, nome, RG, nome da mãe e data de nascimento para ele conferir. Plano gratuito, que recusa ao acabar a cota. Pode processar fora do Brasil |
| Caixa de e-mail do advogado | SES | Entrega do link de acesso e das certidões |
| Provedor de DNS do domínio | Operador (à mão) | Registros do domínio, do certificado e do e-mail |
| GitHub Actions | Operador | CI, deploy com aprovação e publicação deste site |

## Segurança

Veja [Segurança e LGPD](seguranca.md).
