# Architecture and access

## Diagrams

Click a diagram to open it full screen and zoom, or use **Open in new tab**.
{ .screen-only }

### In production: who talks to what

```mermaid
flowchart TB
  adv(["Lawyer's browser"])

  subgraph pub["PUBLIC"]
    cdn["CloudFront<br/>custom domain, HTTPS"]
  end

  subgraph priv["PRIVATE (AWS account)"]
    web["Web Lambda<br/>pages and captcha"]
    fila[["SQS queue<br/>+ dead-letter queue"]]
    trab["Worker Lambda"]
    db[("DynamoDB<br/>accounts, sessions, requests")]
    s3[("S3<br/>PDFs until sent")]
    ses["SES<br/>email sending"]
  end

  subgraph ext["THIRD PARTIES"]
    ia["Document-reading<br/>AI"]
    tst["Portals with captcha<br/>(TST and TRT2)"]
    fisico["Sites where the lawyer<br/>issues (Federal Revenue, CJF,<br/>TJSP, Caixa federal bank...)"]
    outros["Other portals<br/>(next connectors)"]
    caixa(["Lawyer's<br/>mailbox"])
  end

  adv -->|HTTPS| cdn
  adv -->|issues directly, PDF on the device| fisico
  cdn -->|HTTPS + secret header| web
  web --> db
  web -->|issued PDF| s3
  web -->|captcha and immediate issue| tst
  web -->|photo or PDF, optional| ia
  web -->|request| fila
  fila --> trab
  trab --> db
  trab -->|reads and deletes| s3
  trab -.->|no captcha| outros
  web -->|sign-in link| ses
  trab -->|certificates| ses
  ses --> caixa
```

### Deploy and configuration

```mermaid
flowchart LR
  push(["Push to main"]) --> ci["CI: tests, scanners,<br/>Terraform validate"]
  ci --> mud{"Did anything shipped<br/>to production change?"}
  mud -->|no| fim(["No deploy"])
  mud -->|yes| apr["Manual approval<br/>(prod environment)"]
  apr --> oidc["OIDC: short-lived<br/>AWS credential"]
  oidc --> tf["Terraform plan + apply"]
  tf --> aws["Lambdas, CloudFront,<br/>DynamoDB, S3, SQS, SES"]
  ssm[("SSM Parameter Store<br/>URL and origin secret")] -.read at startup.-> aws
```

"Shipped to production" means application code (tests excluded), Go dependencies, the `Makefile`, the
production Terraform and the deploy workflow itself. Docs, tests and CI go through CI without asking for
a deploy. A manual deploy is still possible.

### Issuing a certificate

```mermaid
sequenceDiagram
  autonumber
  actor A as Lawyer
  participant W as Web Lambda
  participant T as Portal with captcha
  participant Q as SQS queue
  participant R as Worker Lambda
  participant E as SES
  A->>W: CPF/CNPJ
  W->>W: stores the request
  loop one captcha per portal
    W->>T: asks for a captcha
    W-->>A: shows the captcha (image and audio)
    A->>W: answer, or "skip"
    W->>T: issues the certificate (immediately)
    Note over A,W: wrong captcha: only that one repeats
  end
  W->>Q: publishes the request
  W-->>A: "you will get it by email"
  Q->>R: delivers the message
  R->>R: runs the connectors without captcha, with retries
  R->>E: one email with every PDF and the summary
```

Portals with a captcha are called right away, because the captcha expires within seconds; everything
else is asynchronous. A request waiting on a captcha can be resumed for 24 hours; then it expires and nothing is sent. After sending, the worker deletes the PDFs; a bucket rule deletes anything left after 3 days.
Messages that fail 5 times go to the dead-letter queue, which raises an alarm.

## Public and private services

**Public** means reachable from the internet without AWS credentials. **Private** means either not
reachable from the internet at all (*network*), or reachable only with credentials (*credentials only*).

| Service | Cloud service | Access | Who reaches it |
|---|---|---|---|
| Atesta website | CloudFront | **Public** | Any browser; inner pages need a session |
| Web application | Lambda + Function URL | **Private** (credentials only) | Only CloudFront: the app rejects requests without the secret origin header |
| Worker | Lambda | **Private** (network) | Only the queue (internal trigger) |
| Request queue and dead-letter queue | SQS | **Private** (credentials only) | Both Lambdas, each through its own role |
| Database | DynamoDB | **Private** (credentials only) | Both Lambdas and the operator's sign-up command |
| Files (PDFs) | S3 | **Private** (credentials only) | Both Lambdas; public access blocked on the bucket |
| Email sending | SES | **Private** (credentials only) | Both Lambdas, only as the domain's sender |
| Configuration and secrets | SSM Parameter Store | **Private** (credentials only) | The Lambdas, at startup |
| Alerts | SNS + CloudWatch | **Private** (credentials only) | Alarms; notices go by email to the operator |
| Terraform state | S3 | **Private** (credentials only) | The deploy (OIDC role) and the operator |

### What the app exposes

| Route | No sign-in? | Purpose |
|---|---|---|
| `/entrar` | Yes | Ask for a sign-in link (same answer for any email, rate limited per email and per IP) |
| `/entrar/confirmar` | Yes | Link page; only clicking **Entrar** (POST) uses up the link |
| `/estaticos/*`, `/saude` | Yes | CSS, JS, images; health check. The file version is part of the path: the current one is cached for a year, any other is served uncached |
| `/emitir`, `/emitir/documento`, `/pedidos`, `/conectores`, `/conectores/novidades`, `/guia` | No | The lawyer's work; each lawyer sees only their own requests |

## External dependencies

| Dependency | Called by | Notes |
|---|---|---|
| CNDT portal (TST) | Web Lambda | Public API without sign-in; needs a captcha solved by the lawyer |
| TRT2 certificate portal (PJe) | Web Lambda | Public API without sign-in; needs a captcha solved by the lawyer. Returns a web page, and Atesta generates the PDF |
| TRT2 site (paper cases) | The lawyer's browser | Refuses programs: Atesta only builds the form with the document number. The PDF never goes through our servers, the name goes straight from the browser and the email only carries the link |
| CJF site (3rd Region Federal Justice) | The lawyer's browser | Only accepts requests made on its own site: Atesta copies the document number, opens the link (no data in it) and shows the steps. CJF delivers the certificate straight to the lawyer |
| Federal Revenue site (federal tax debts, with PGFN) | The lawyer's browser | Requires its own captcha: Atesta copies the document number, opens the link (no data in it) and shows the steps. The PDF downloads to the lawyer's device |
| Caixa site (FGTS compliance) | The lawyer's browser | Blocks programs: Atesta copies the document number, opens the link (no data in it) and shows the steps. The lawyer saves the certificate as a PDF |
| São Paulo City Hall site (business taxes) | The lawyer's browser | Blocks programs and has a captcha: copy and paste, with the steps |
| TJSP sites (SAJ and eproc) | The lawyer's browser | SAJ requires reCAPTCHA; the link carries only the certificate type and the kind of person. eproc requires the lawyer's gov.br login |
| Sefaz-SP site (state debts, with PGE) | The lawyer's browser | Requires the lawyer's gov.br login: Atesta copies the CPF or the CNPJ root and opens the link (no data in it) |
| RI Digital and Busca CEP (property; deeds and powers of attorney) | The lawyer's browser | Login and payment are the lawyer's own, on the site; none of it goes through Atesta |
| Document-reading AI (Cloudflare Workers AI) | Web Lambda | Optional. Receives the file sent by the lawyer and returns the CPF/CNPJ, name, RG (ID number), mother's name and date of birth for them to check. Free plan, which refuses once the quota is used up. May process outside Brazil |
| Lawyer's mailbox | SES | Delivers the sign-in link and the certificates |
| Domain DNS provider | Operator (by hand) | Records for the domain, the certificate and email |
| GitHub Actions | Operator | CI, deploy with approval and publishing this site |

## Security

See [Security and data protection](seguranca.md).
