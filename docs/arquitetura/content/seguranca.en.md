# Security and data protection

What is here is what the code and the account configuration prove.

## Lawyer access

- **No password:** sign-in is by a link sent to the email, valid for 15 minutes and usable once. The
  database stores only a *hash* of the link, never the link.
- **Link safe from bots:** opening the link does not sign in; the lawyer has to click **Entrar**. Email
  scanners that open links on their own cannot use it up.
- **No account enumeration:** the sign-in page answers the same for any email. Link requests are rate
  limited per email and per IP.
- **Session:** a `__Host-` cookie with `HttpOnly`, `Secure` and `SameSite=Lax`, valid for 30 days; the
  database stores only a *hash* of the identifier.
- **Each lawyer sees only their own:** a lawyer cannot open another lawyer's request (tested).
- **Closed sign-up:** the operator creates accounts; there is no self sign-up.

## Page protection

- **Forms:** protection against forged cross-site requests (CSRF), based on the request's origin.
- **Headers:** HSTS, a strict content policy (CSP: only the site's own resources; forms only to the site
  itself and to the court where the lawyer issues directly), no framing, and
  `Referrer-Policy: no-referrer` so the sign-in link does not leak to other sites.
- **Single entry point:** the app rejects requests without the secret header that only CloudFront
  sends; the function's direct address serves no pages.
- **Portal abuse:** an hourly limit on calls, per lawyer on each portal, with an alarm when it is hit.

## Encryption

- **In transit:** HTTPS along the whole path (browser → CloudFront → function → AWS services). On the
  custom domain the minimum is TLS 1.2.
- **At rest:** DynamoDB, S3 (SSE-S3) and SQS with AWS-managed encryption; the origin secret is stored in
  SSM as a `SecureString`.

!!! warning "Exception: CloudFront's default address"
    The `*.cloudfront.net` address still answers with CloudFront's default certificate, which accepts
    TLS 1.0 and cannot be hardened. Links sent by email use only the custom domain, which requires
    TLS 1.2.

## Personal data (Brazil's LGPD)

| Data | Where | How long |
|---|---|---|
| Lawyer's email | DynamoDB | While the account exists |
| Sign-in link (*hash*) | DynamoDB | 15 minutes (expires on its own) |
| Session (*hash*) | DynamoDB | 30 days (expires on its own) |
| CPF/CNPJ checked and request status | DynamoDB | 30 days (expires on its own) |
| Document sent for reading (ID, licence, articles) | Function memory and Cloudflare's AI, which states it neither keeps nor trains on it | Only while reading |
| Name of the person checked | The lawyer's browser tab; goes from there straight to the court (TRT2 paper cases), or the lawyer copies it to the TJSP site | Until the tab closes |
| RG, mother's name and date of birth of the person checked, if read by the AI | The lawyer's browser tab; the lawyer copies them to the Federal Revenue or TJSP site | Until the tab closes |
| Progress of certificates issued on official sites (request code, portal, time the site was opened and what was marked; no data about the person checked) | The lawyer's browser | Last 20 requests |
| Certificate PDFs | S3 | Deleted right after sending; a bucket rule deletes anything left after 3 days |
| Request queue | SQS | At most 1 day |
| Technical logs | CloudWatch | 30 days; the logged events do not include CPF/CNPJ or email |

- What we store stays in the São Paulo region; the database has point-in-time recovery (PITR) on.
- **International transfer:** only the optional AI document reading may be processed outside Brazil. The screen
  says so before the upload, and typing the CPF or CNPJ avoids the transfer.

## Continuous delivery

- **No stored keys:** GitHub assumes an AWS role through OIDC, bound to this repository and to the
  production environment; the credential lasts only for the deploy.
- **Manual approval** on every production deploy.
- **Checks on every push:** tests (including concurrency), vulnerability analysis of dependencies and
  code, validation and scanning of the infrastructure as code, secret scanning and CodeQL.

## Monitoring

CloudWatch alarms email the operator when the app logs errors, messages reach the dead-letter queue,
portals keep failing, the portal call limit is being hit, document readings fail or the AI token is about to expire.
