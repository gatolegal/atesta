# Atesta architecture

Atesta is a web service for lawyers. The lawyer enters the CPF or CNPJ (Brazilian individual or company
tax ID) of the person or company to check, and Atesta issues the certificates on the courts' and public
agencies' portals (the *connectors*) and delivers all of them in a single email, with the PDFs attached.
There are thirteen connectors today. Atesta issues two: the labor-debt clearance certificate (CNDT) from the
Superior Labor Court (TST) and the labor-lawsuit certificate for electronic cases from the 2nd Region Labor
Court (TRT2). The lawyer issues the other eleven on the agency's site, with help from Atesta, and the PDF is not
in the Atesta email: TRT2 paper cases; 3rd Region Federal Justice (CJF); federal taxes, from the Federal Revenue
and PGFN (the federal attorney for tax debts); FGTS (severance fund) compliance, from Caixa, a federal bank;
São Paulo City Hall business taxes; civil, criminal and eproc 1st-instance certificates from the São Paulo State
Court (TJSP); São Paulo State debts, from Sefaz and PGE; and two searches paid by the lawyer, for property (RI
Digital) and for deeds and powers of attorney (Busca CEP). Sign-up is closed: the operator creates the accounts.

## At a glance

| | |
|---|---|
| Hosting | AWS, São Paulo region (sa-east-1): data stays in Brazil and portals see a Brazilian IP |
| Public entry point | One CloudFront distribution, on a custom domain with HTTPS |
| Compute | Two Go Lambda functions: the web app and the queue worker |
| Data | DynamoDB (accounts, sessions, requests) and S3 (PDFs, deleted after sending), both private |
| Email | Amazon SES, with DKIM, SPF and DMARC on the sender's domain |
| Deploy | GitHub Actions with manual approval and short-lived credentials (OIDC), via Terraform |
| Estimated monthly cost | Under US$ 1 up to 1,000 requests a month ([details](recursos-e-custos.md)) |

## How a lawyer uses it

1. Signs in with their email: gets a sign-in link valid for 15 minutes (no password).
2. Turns on the connectors they want.
3. Enters the CPF or CNPJ and, when the portal requires it, types the captchas, one per screen.
4. Gets one email with every certificate and a summary of what failed and why.

## Pages

- [Architecture and access](arquitetura.md): diagrams, public and private services, main flows.
- [Security and data protection](seguranca.md): authentication, page protection and data retention.
- [Resources and cost](recursos-e-custos.md): each cloud resource and its estimated monthly cost.

*Last reviewed: 2026-12-29.*
