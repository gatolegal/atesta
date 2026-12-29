# Atesta

> Certificates for lawyers, without the queue. · [Versão em português](README.md)

To check a person's or company's background and debts, a Brazilian lawyer today visits more than ten
government portals, types the same data into each one, and downloads one certificate at a time. With
**Atesta**, the lawyer enters the CPF or CNPJ once, taps **Issue certificates**, and receives **a
single email with every certificate attached**.

- **Passwordless:** sign-in by magic link sent to the email.
- **Invite only:** sign-up is closed; the administrator creates accounts.
- **Mobile first:** works on phones and desktops; installable as an app (PWA).
- **Asynchronous:** the lawyer can close the page; the email arrives when the portals respond.
- **Privacy (LGPD):** certificates are deleted from our servers right after delivery; the queried
  document expires from the database in 30 days; nothing goes to logs.

The code uses Portuguese names to match the Brazilian legal domain (CPF, CNPJ, certidão, pedido).

## Connectors

Each portal is a connector the lawyer turns on or off under **Conectores**. Accounts start with no
connector enabled: on first access, the **guide** (also in the menu) explains how to enable and use
the first connector and goes straight to the first issuance. When a new portal is released, the **Emitir**
screen shows a notice until the lawyer chooses to configure it or carry on without it.

| Portal | Certificate | Status | Lawyer interaction |
|---|---|---|---|
| TST | Labor debt clearance certificate (CNDT) | ✅ available | Type the portal's captcha (1 field) |
| TRT 2nd Region | Labor lawsuits, electronic cases (PJe) | ✅ available | Type the portal's captcha (1 field) |
| TRT 2nd Region | Labor lawsuits, paper cases | ✅ available | Type the full name and issue on the court's site, with the CPF/CNPJ already filled in |
| CJF | Federal Justice, 3rd Region (TRF3, SP and MS), civil and criminal | ✅ available | Paste the CPF/CNPJ and request it on the CJF site, one type at a time |
| Federal Revenue/PGFN | Federal tax and federal active debt clearance | ✅ available | Paste the CPF and date of birth, or the CNPJ, and issue on the Federal Revenue site |
| Caixa | FGTS (severance fund) compliance certificate, employers only | ✅ available | Paste the CNPJ or CPF, issue on the Caixa site and save the PDF |
| São Paulo City Hall | Municipal business taxes (ISS, fees and ITBI); not IPTU, which is per property | ✅ available | Paste the CPF/CNPJ and type the captcha on the City Hall site |
| TJSP (SAJ) | Civil lawsuits, 1st instance | ✅ available | The site opens with the certificate type selected; paste name, RG (ID number), CPF/CNPJ and email |
| TJSP (SAJ) | Criminal lawsuits and sentences, 1st instance | ✅ available | Same as civil, plus mother's name and date of birth (individuals) |
| TJSP (eproc) | Civil and criminal, 1st instance; required complement to the SAJ ones | 🧪 in testing | Sign in with gov.br, silver or gold level |
| Sefaz/PGE-SP | São Paulo State single debt clearance certificate | 🧪 in testing | Sign in with gov.br, silver or gold level; paste the CPF or the CNPJ root |
| RI Digital (ONR) | National property search; not a certificate | 🧪 in testing | Account on the site; **paid** by the lawyer, per state |
| CNB (Busca CEP) | Deeds and powers of attorney since 2006; not a certificate | 🧪 in testing | Digital certificate; **paid** by the lawyer, per search |
| CNIB | Asset freezes | ❌ not feasible | The site only shows the holder's own CPF or CNPJ |

The TRT2 portal returns the certificate as a web page: Atesta checks the searched document and generates a
PDF with the full text and the verification code. It does not cover paper cases or permanently archived ones.

TRT2's paper-case system does not serve programs. So the request page opens the court's site with the data
filled in, and the official PDF downloads to the lawyer's device. It is not in the e-mail, which only carries
the link to issue it; the other certificates do not wait for this step. The name goes straight from the
browser to the court, and Atesta does not store it.

The Federal Justice Council (CJF) unified certificate only accepts requests made on its own site and takes no
data from the link. The request page copies the CPF or CNPJ, opens the CJF site and shows the steps for the 3rd
Region (TRF3 and the federal courts in SP and MS). CJF delivers the certificate to the lawyer, as a
download and by e-mail (within 6 hours), outside the Atesta e-mail.

The Federal Revenue site requires its own captcha and takes no data from the link either. The request page copies
the CPF or CNPJ and opens the site; if the AI read the date of birth on the document, there is a button to copy it.
The date stays only in the browser tab, and the PDF downloads to the lawyer's device.

The Caixa site blocks programs and takes no data from the link either: the request page copies the CNPJ or CPF,
opens the site and shows the steps. There is no download; the lawyer saves the certificate as a PDF from the print
dialog.

The other portals use the same copy-and-paste card. São Paulo City Hall blocks programs and has a captcha. TJSP
uses reCAPTCHA, but its link accepts the certificate type and the kind of person, which come already selected.
eproc and Sefaz require the lawyer's own gov.br login; RI Digital and Busca CEP require an account or digital
certificate and are paid directly by the lawyer. No password or payment goes through Atesta.

On the request page, each certificate the lawyer issues takes one line with its status: to issue, site opened or
issued. Atesta cannot see the official site, so the lawyer marks "Já emiti" (already issued). This stays only in that browser.

### Federal Revenue/PGFN: paid path

For the commercial phase, SERPRO's official API, [Consulta CND](https://loja.serpro.gov.br/product/consultacnd),
issues the certificate with no captcha and no action from the lawyer, and the PDF would go in the Atesta e-mail.
It is not in use.

- **Price (2026-12-22):** R$ 0.8788 per query up to 5,000 a month, with no monthly fee or minimum; it drops with
  volume (R$ 0.8265 from 5,001 to 10,000). Examples: 100 queries, R$ 87.88; 1,000, R$ 878.80.
- **Also charged** when the certificate is not issued or is still being processed. Service errors are not charged.
- **Sign-up:** with the company's digital certificate (e-CNPJ). There is a free demonstration environment.

## Reading documents with AI

Optional: reads the CPF/CNPJ, name, RG (ID number), mother's name and date of birth from an ID card, driver's licence,
CNPJ card or articles of association. The number fills in the screen; the rest becomes copy buttons on the portals that ask for it. Typing is always available, and the screen does not offer the upload when the AI is not configured.

- **Zero cost:** Cloudflare Workers AI on the free plan (10,000 neurons a day). Once used up, the API refuses
  instead of charging, and the lawyer types.
- **Privacy:** the file only goes through memory. Cloudflare states it neither keeps nor trains on the content,
  but may process it outside Brazil; the screen says so before the upload.
- **The AI only suggests:** the CPF/CNPJ must have valid check digits, and the lawyer confirms it. The RG cannot be validated: check it.
- **Limits:** a PDF must hold the data as text or as JPEG images, like the digital driver's licence (otherwise, send a photo); 4 MB per file; 20 readings per hour and 50 per day per account.

Connectors are built **one at a time**, always choosing the path with the least user interaction.

## How it works

```mermaid
flowchart LR
  A[Lawyer<br/>phone/desktop] -->|HTTPS| CF[CloudFront]
  CF --> W[web Lambda<br/>Go]
  W -->|captcha right away| TST[Portals with captcha<br/>TST and TRT2]
  W --> DB[(DynamoDB)]
  W --> S3[(S3<br/>temporary certificates)]
  W --> Q[[SQS]]
  Q --> T[worker Lambda<br/>Go]
  T -->|other portals in parallel| P[Portals]
  T --> SES[SES] -->|1 email with attachments| A
```

1. The lawyer types the CPF/CNPJ (alphanumeric CNPJ supported).
2. Captchas show up one at a time and each certificate is issued right away (the image expires in
   60 s). A wrong captcha only repeats that portal, and any of them can be skipped. The request can be
   resumed for 24 hours.
3. After the last captcha, the request goes to a queue; the worker queries the other portals in parallel, retrying when a
   portal is unstable.
4. A single email goes out with every certificate and a summary of what failed and why.

## Architecture

Site with diagrams, public and private services, security and cost:
<https://gatolegal.github.io/atesta/en/> (source in `docs/arquitetura/`; published by the `pages`
workflow on every push to `main` that changes the site; local preview: `cd docs/arquitetura && mkdocs serve`).

- **Go** (standard library for HTTP, templates, crypto, MIME email and logging), DDD + Clean
  Architecture. External dependencies: AWS SDK v2 and aws-lambda-go.
- **AWS sa-east-1** (data stays in Brazil): arm64 Lambda, Function URL behind CloudFront, on-demand
  DynamoDB with TTL, S3 with lifecycle rules, SQS + DLQ, SES, SSM Parameter Store, CloudWatch.
- **Terraform** for all infrastructure; **GitHub Actions** with OIDC (no AWS keys stored in GitHub).
- Principles: 12-factor, SOLID, DRY, KISS, YAGNI; TDD focused on business risks.

## Running locally

Requirements: Go 1.27+. For `make verificar`, also Docker and Terraform.

```bash
make dev        # http://localhost:8080 with in-memory data; account: dev@atesta.local
```

Emails (sign-in link and certificates) are written to `tmp/emails/*.eml` and also logged. Issuing a
certificate calls the real portals (TST and TRT2).

```bash
make testar             # unit tests
make testar-integracao  # AWS adapters against DynamoDB Local
make verificar          # everything that runs before each push
```

Configuration is environment-only (`ATESTA_*` variables); see the table in the
[Portuguese README](README.md#configuração).

## Deployment

1. **Once**, with the Atesta account profile: `AWS_PROFILE=atesta terraform -chdir=infra/bootstrap init && AWS_PROFILE=atesta terraform -chdir=infra/bootstrap apply -var conta_aws=<account id>`
   (creates the state bucket and the GitHub OIDC role). The `conta_aws` variable is a guard: Terraform
   refuses to run if the credentials belong to another account. The GitHub role only accepts the
   repository's immutable OIDC `sub` (with the owner and repo IDs, variable `sub_oidc_repositorio`): if the
   repository is transferred or recreated, check the value with
   `gh api repos/<owner>/<repo>/actions/oidc/customization/sub --jq .sub_claim_prefix`.
2. In GitHub, create the `prod` environment with required reviewers and the variables
   `AWS_CONTA`, `AWS_ROLE_DEPLOY`, `TF_STATE_BUCKET`, `EMAIL_REMETENTE`, `EMAIL_ALERTAS` and, optionally, `EMAIL_DMARC`.
3. Every push to `main` with green CI that changes something shipped to production (`cmd/`,
   non-test `internal/`, `go.mod`/`go.sum`, `Makefile`, `infra/prod/` or `deploy.yml`) makes CI call
   the `deploy` workflow: after approval, `terraform plan` and `apply`. Docs, tests, CI and bootstrap
   don't ask for approval; to force a deploy, run `deploy` by hand (Actions → deploy → Run workflow).
4. Add the records from the `dns_email` output (`terraform -chdir=infra/prod output dns_email`) to the
   sender domain's DNS: 3 DKIM CNAMEs, the MAIL FROM (`envio.<domain>`) MX and SPF, and DMARC (starts at `p=none`; reports go to the optional `EMAIL_DMARC` variable, default `EMAIL_ALERTAS`, which must be
   in the sender's domain or in a domain that publishes the `_report._dmarc` authorization; the plan warns otherwise). Check the first reports and, once clean, raise it to `p=quarantine`. SES verifies
   the domain on its own. Also confirm the SNS alert subscription.
5. Request SES production access in the console and wait for approval before using the system; check with
   `AWS_PROFILE=atesta aws sesv2 get-account --region sa-east-1 --query ProductionAccessEnabled` (must be
   `true`; the region is the `regiao` variable, default `sa-east-1`). Until then no email goes out:
   the Lambdas' send permission covers only the domain identity, and in the sandbox SES answers
   `AccessDenied` (see `infra/prod/email.tf`).
6. Register each lawyer (closed sign-up) with your AWS credentials:
   `make cadastrar EMAIL=ana@firm.com.br`. New accounts start with no connector enabled; on first
   access, a guide walks the lawyer through enabling the first one.
7. Custom domain (optional), in two stages because DNS lives outside AWS:
   1. Re-apply `infra/bootstrap` (step 1) if it predates the ACM permissions; the deploy does not apply
      it. Create the `DOMINIO_APP` environment variable (e.g. `atesta.gatolegal.com.br`) and run the
      deploy; it requests the certificate (ACM, us-east-1). Publish both records from the `dns_app`
      output (`terraform -chdir=infra/prod output dns_app`): `validacao` and `dominio` (CNAME to
      CloudFront, which answers 403 until stage 2). Wait until the certificate is `ISSUED`.
   2. Create `DOMINIO_APP_ATIVO=true` and run the deploy: CloudFront starts serving the domain and email
      links start using it. Check: request a sign-in link and see that it points to the new domain. The
      `*.cloudfront.net` address keeps working (with CloudFront's default certificate).

`EMAIL_REMETENTE` is a plain address, e.g. `nao-responda@atesta.gatolegal.com.br`; the domain after the `@`
becomes the SES identity (2048-bit DKIM, aligned SPF and DMARC). New accounts start in the SES sandbox
(delivers only to verified addresses); hence step 5.

## Estimated cost

Up to about 1,000 requests/month, **under US$ 2/month** (services fit the always-free tier; SES usage
and the domain are paid). Paid options: AWS WAF (~US$ 6/month) and certificate aggregators for
portals with hard captchas.

## Security

Single-use magic links (only the hash is stored), `__Host-` HttpOnly/Secure/SameSite session cookie,
CSRF protection via `Sec-Fetch-Site`/`Origin`, strict CSP, closed sign-up, rate limits on link requests
and portal queries (60/hour per lawyer on each portal, with an alarm when hit), direct Lambda
access blocked, least-privilege IAM per function, encryption at rest and TLS only.
To report a vulnerability, open a private advisory (Security → Report a vulnerability).

## License

Not yet defined. All rights reserved until the commercial model is decided.
