# Recursos e custos

Inventário feito na conta de produção com comandos só de leitura em 2026-12-14. Valores em dólar, por
mês, estimados com os preços de lista da AWS para a região de São Paulo (sa-east-1) e com as cotas
gratuitas que não expiram. **Preços de referência: dezembro de 2026**; confira nas páginas de preço da
AWS antes de decisões de orçamento.

**Gasto real registrado no faturamento de 1 a 13 de dezembro de 2026: US$ 0,00** (a conta ficou dentro
das cotas gratuitas).

## Cenários

- **100 pedidos/mês:** um escritório pequeno.
- **1.000 pedidos/mês:** dez escritórios ativos.

Premissas por pedido: 1,5 e-mail (o das certidões e, em média, meio link de acesso), anexo de cerca de
130 KB por e-mail, cerca de 10 gravações e 30 leituras no banco, e 20 requisições ao site.

## Recursos

| Recurso | Para quê | 100/mês | 1.000/mês |
|---|---|---|---|
| CloudFront (distribuição) | Entrada pública, HTTPS | US$ 0,00 | US$ 0,00 |
| Certificado ACM público | HTTPS no domínio próprio | US$ 0,00 | US$ 0,00 |
| Lambda web (arm64, 256 MB) | Páginas e captcha | US$ 0,00 | US$ 0,00 |
| Lambda trabalhador (arm64, 256 MB) | Fila, conectores sem captcha, e-mail | US$ 0,00 | US$ 0,00 |
| SQS (fila + fila de erros) | Pedidos assíncronos | US$ 0,00 | US$ 0,00 |
| DynamoDB sob demanda + PITR | Contas, sessões, pedidos | < US$ 0,01 | ~ US$ 0,03 |
| S3 (PDFs) | Certidões até o envio | < US$ 0,01 | < US$ 0,01 |
| SES | E-mails com anexos | ~ US$ 0,02 | ~ US$ 0,17 |
| CloudWatch (logs, 6 alarmes, métricas por log) | Observabilidade | US$ 0,00 | US$ 0,00 |
| SNS | Alertas por e-mail ao operador | US$ 0,00 | US$ 0,00 |
| SSM Parameter Store (padrão) | URL e segredo de origem | US$ 0,00 | US$ 0,00 |
| S3 (estado do Terraform) | Deploy | < US$ 0,01 | < US$ 0,01 |
| IAM, OIDC do GitHub | Permissões e deploy sem chaves | US$ 0,00 | US$ 0,00 |
| IA de leitura de documentos (Cloudflare Workers AI) | Opcional: lê CPF/CNPJ, nome, RG, mãe e nascimento | US$ 0,00 | US$ 0,00 |
| GitHub Actions e Pages | CI, deploy, este site | US$ 0,00 | US$ 0,00 |
| **Total estimado** | | **~ US$ 0,03** | **~ US$ 0,22** |

## Como os custos foram calculados

- **Lambda:** cota gratuita mensal de 1 milhão de requisições e 400 mil GB-segundo. A 1.000 pedidos:
  web 20.000 req × 0,25 GB × 0,3 s ≈ 1.500 GB-s; trabalhador 1.000 × 0,25 GB × 5 s ≈ 1.250 GB-s.
  Bem abaixo da cota.
- **SES:** US$ 0,10 por 1.000 e-mails + US$ 0,12 por GB de anexo. A 1.000 pedidos:
  1.500 e-mails × US$ 0,0001 = US$ 0,15; 1.500 × 130 KB ≈ 0,2 GB × US$ 0,12 ≈ US$ 0,02.
- **DynamoDB:** cobrado por milhão de gravações e leituras sob demanda; 10.000 gravações e 30.000
  leituras custam centavos. Armazenamento dentro dos 25 GB gratuitos; o PITR cobra por GB e a tabela
  tem poucos KB.
- **SQS, SNS, CloudWatch, CloudFront:** dentro das cotas gratuitas (1 milhão de mensagens SQS; 1.000
  e-mails SNS; 5 GB de logs e 10 alarmes; 1 TB e 10 milhões de requisições no CloudFront).
- **ACM, SSM padrão, IAM, chaves gerenciadas pela AWS:** sem cobrança.
- **IA:** plano gratuito da Cloudflare, 10 mil neurons por dia. Ao acabar, a API recusa em vez de cobrar.

## Não incluído

- **Domínio:** o Atesta usa um subdomínio do domínio da empresa, cuja anuidade no registro.br
  (cerca de R$ 40/ano) é compartilhada. O DNS fica no registro.br, sem Route 53.
- **Opcionais pagos, fora do ar hoje:**
    - AWS WAF na frente do CloudFront: cerca de US$ 5/mês por web ACL + US$ 1 por regra + US$ 0,60 por
      milhão de requisições. Hoje o limite de uso está na aplicação.
    - Agregadores de certidões, para portais com captcha difícil: cobram por consulta.
    - API Consulta CND, do SERPRO, prevista para a fase de comercialização: emite a certidão da Receita/PGFN sem
      ação do advogado. R$ 0,8788 por consulta até 5.000 por mês, sem mensalidade (preço de 2026-12-22): cerca de
      R$ 88 para 100 consultas e R$ 879 para 1.000. Cobra também a consulta que não gera certidão.
- **Impostos** e variações de câmbio.
