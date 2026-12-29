# Resources and cost

Inventory taken in the production account with read-only commands on 2026-12-14. Amounts in US dollars
per month, estimated with AWS list prices for the São Paulo region (sa-east-1) and the free tiers that
do not expire. **Reference prices: December 2026**; check the AWS pricing pages before budget decisions.

**Actual spend recorded in billing from December 1 to 13, 2026: US$ 0.00** (the account stayed within
the free tiers).

## Scenarios

- **100 requests/month:** one small law firm.
- **1,000 requests/month:** ten active firms.

Assumptions per request: 1.5 emails (the certificates email and, on average, half a sign-in link),
about 130 KB of attachment per email, about 10 writes and 30 reads in the database, and 20 requests to
the website.

## Resources

| Resource | Purpose | 100/month | 1,000/month |
|---|---|---|---|
| CloudFront (distribution) | Public entry point, HTTPS | US$ 0.00 | US$ 0.00 |
| Public ACM certificate | HTTPS on the custom domain | US$ 0.00 | US$ 0.00 |
| Web Lambda (arm64, 256 MB) | Pages and captcha | US$ 0.00 | US$ 0.00 |
| Worker Lambda (arm64, 256 MB) | Queue, connectors without captcha, email | US$ 0.00 | US$ 0.00 |
| SQS (queue + dead-letter queue) | Asynchronous requests | US$ 0.00 | US$ 0.00 |
| DynamoDB on-demand + PITR | Accounts, sessions, requests | < US$ 0.01 | ~ US$ 0.03 |
| S3 (PDFs) | Certificates until sent | < US$ 0.01 | < US$ 0.01 |
| SES | Emails with attachments | ~ US$ 0.02 | ~ US$ 0.17 |
| CloudWatch (logs, 6 alarms, log metrics) | Observability | US$ 0.00 | US$ 0.00 |
| SNS | Email alerts to the operator | US$ 0.00 | US$ 0.00 |
| SSM Parameter Store (standard) | URL and origin secret | US$ 0.00 | US$ 0.00 |
| S3 (Terraform state) | Deploy | < US$ 0.01 | < US$ 0.01 |
| IAM, GitHub OIDC | Permissions and keyless deploy | US$ 0.00 | US$ 0.00 |
| Document-reading AI (Cloudflare Workers AI) | Optional: reads CPF/CNPJ, name, RG, mother's name and date of birth | US$ 0.00 | US$ 0.00 |
| GitHub Actions and Pages | CI, deploy, this site | US$ 0.00 | US$ 0.00 |
| **Estimated total** | | **~ US$ 0.03** | **~ US$ 0.22** |

## How the costs are calculated

- **Lambda:** monthly free tier of 1 million requests and 400,000 GB-seconds. At 1,000 requests:
  web 20,000 req × 0.25 GB × 0.3 s ≈ 1,500 GB-s; worker 1,000 × 0.25 GB × 5 s ≈ 1,250 GB-s.
  Well under the free tier.
- **SES:** US$ 0.10 per 1,000 emails + US$ 0.12 per GB of attachments. At 1,000 requests:
  1,500 emails × US$ 0.0001 = US$ 0.15; 1,500 × 130 KB ≈ 0.2 GB × US$ 0.12 ≈ US$ 0.02.
- **DynamoDB:** billed per million on-demand writes and reads; 10,000 writes and 30,000 reads cost
  cents. Storage within the free 25 GB; PITR is billed per GB and the table holds a few KB.
- **SQS, SNS, CloudWatch, CloudFront:** within the free tiers (1 million SQS messages; 1,000 SNS emails;
  5 GB of logs and 10 alarms; 1 TB and 10 million requests on CloudFront).
- **ACM, standard SSM, IAM, AWS-managed keys:** no charge.
- **AI:** Cloudflare's free plan, 10,000 neurons a day. Once used up, the API refuses instead of charging.

## Not included

- **Domain:** Atesta uses a subdomain of the company's domain, whose yearly fee at the Brazilian
  registry (about R$ 40/year) is shared. DNS is hosted at the registry, without Route 53.
- **Paid options, not in use today:**
    - AWS WAF in front of CloudFront: about US$ 5/month per web ACL + US$ 1 per rule + US$ 0.60 per
      million requests. Rate limiting lives in the application today.
    - Certificate aggregators, for portals with hard captchas: they charge per lookup.
    - SERPRO's Consulta CND API, planned for the commercial phase: issues the Federal Revenue/PGFN certificate
      with no action from the lawyer. R$ 0.8788 per query up to 5,000 a month, no monthly fee (price as of
      2026-12-22): about R$ 88 for 100 queries and R$ 879 for 1,000. Queries that yield no certificate are charged too.
- **Taxes** and exchange-rate changes.
