# Arquitetura do Atesta

O Atesta é um serviço web para advogados. O advogado informa o CPF ou CNPJ de quem quer consultar, e o
Atesta emite as certidões nos portais dos tribunais e órgãos públicos (os *conectores*) e entrega todas
em um único e-mail, com os PDFs anexados. Hoje há treze conectores. O Atesta emite duas: a Certidão Negativa de Débitos
Trabalhistas (CNDT), do TST, e a de ações trabalhistas em processos eletrônicos, do TRT da 2ª Região.
As outras onze o advogado emite no site do órgão, com a ajuda do Atesta, e o PDF não vai no e-mail do Atesta:
processos físicos do TRT da 2ª Região; Justiça Federal da 3ª Região, do CJF; débitos federais, da Receita e da
PGFN; regularidade do FGTS, da Caixa; tributos mobiliários da Prefeitura de São Paulo; cível, criminal e eproc
de 1º grau, do TJSP; débitos do Estado de São Paulo, da Sefaz e da PGE; e duas pesquisas pagas pelo advogado,
de imóveis (RI Digital) e de escrituras e procurações (Busca CEP). O cadastro é fechado: as contas são criadas pelo operador.

## Em resumo

| | |
|---|---|
| Hospedagem | AWS, região São Paulo (sa-east-1): dados no Brasil e IP brasileiro para os portais |
| Entrada pública | Uma distribuição CloudFront, em domínio próprio com HTTPS |
| Computação | Duas funções Lambda em Go: a web e o trabalhador da fila |
| Dados | DynamoDB (contas, sessões, pedidos) e S3 (PDFs, apagados depois do envio), ambos privados |
| E-mail | Amazon SES, com DKIM, SPF e DMARC no domínio do remetente |
| Deploy | GitHub Actions com aprovação manual e credenciais temporárias (OIDC), via Terraform |
| Custo mensal estimado | Menos de US$ 1 até 1.000 pedidos por mês ([detalhes](recursos-e-custos.md)) |

## Como o advogado usa

1. Entra com o e-mail: recebe um link de acesso que vale 15 minutos (sem senha).
2. Ativa os conectores que quer usar.
3. Informa o CPF ou CNPJ e, quando o portal exige, digita os captchas, um por tela.
4. Recebe um único e-mail com todas as certidões e um resumo do que falhou e por quê.

## Páginas

- [Arquitetura e acesso](arquitetura.md): diagramas, serviços públicos e privados, fluxos principais.
- [Segurança e LGPD](seguranca.md): autenticação, proteção das páginas e retenção de dados.
- [Recursos e custos](recursos-e-custos.md): cada recurso na nuvem e o custo mensal estimado.

*Revisado em 2026-12-29.*
