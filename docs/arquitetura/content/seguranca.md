# Segurança e LGPD

O que está aqui é o que o código e a configuração da conta comprovam.

## Acesso do advogado

- **Sem senha:** o login é por link enviado ao e-mail, que vale 15 minutos e só pode ser usado uma vez.
  O banco guarda apenas o *hash* do link, não o link.
- **Link protegido de robôs:** abrir o link não entra; é preciso clicar em **Entrar**. Assim, os
  antivírus de e-mail que abrem links sozinhos não gastam o acesso.
- **Sem revelar quem tem conta:** a tela de login responde igual para qualquer e-mail. Há limite de
  pedidos de link por e-mail e por IP, contra abuso.
- **Sessão:** cookie `__Host-` com `HttpOnly`, `Secure` e `SameSite=Lax`, válido por 30 dias; o banco
  guarda só o *hash* do identificador.
- **Cada um vê só o seu:** um advogado não consegue abrir pedido de outro (testado).
- **Cadastro fechado:** contas são criadas pelo operador; não há autocadastro.

## Proteção das páginas

- **Formulários:** proteção contra requisições forjadas de outros sites (CSRF), pela origem do pedido.
- **Cabeçalhos:** HSTS, política de conteúdo restrita (CSP: só recursos do próprio site; formulários só para o próprio site e
  para o tribunal em que o advogado emite direto), proibição de
  abrir em *frame* e `Referrer-Policy: no-referrer`, para o link de acesso não vazar para outros sites.
- **Entrada única:** a aplicação recusa quem chega sem o cabeçalho secreto que só o CloudFront envia;
  o endereço direto da função não serve páginas.
- **Abuso dos portais:** limite de consultas por hora, por advogado em cada portal, com alarme quando é atingido.

## Criptografia

- **Em trânsito:** HTTPS em toda a cadeia (navegador → CloudFront → função → serviços da AWS). No domínio
  próprio, o mínimo é TLS 1.2.
- **Em repouso:** DynamoDB, S3 (SSE-S3) e SQS com criptografia gerenciada pela AWS; o segredo de origem
  fica no SSM como `SecureString`.

!!! warning "Exceção: endereço padrão do CloudFront"
    O endereço `*.cloudfront.net` continua respondendo com o certificado padrão do CloudFront, que aceita
    TLS 1.0 e não pode ser endurecido. Os links enviados por e-mail usam só o domínio próprio, que exige
    TLS 1.2.

## Dados pessoais (LGPD)

| Dado | Onde | Por quanto tempo |
|---|---|---|
| E-mail do advogado | DynamoDB | Enquanto a conta existir |
| Link de acesso (*hash*) | DynamoDB | 15 minutos (expira sozinho) |
| Sessão (*hash*) | DynamoDB | 30 dias (expira sozinha) |
| CPF/CNPJ consultado e situação do pedido | DynamoDB | 30 dias (expira sozinho) |
| Documento enviado para leitura (RG, CNH, contrato) | Memória da função e IA da Cloudflare, que declara não guardar nem treinar com ele | Só durante a leitura |
| Nome do consultado | Aba do navegador do advogado; vai dali direto ao tribunal (processos físicos do TRT2), ou o advogado o copia para o site do TJSP | Até fechar a aba |
| RG, nome da mãe e data de nascimento do consultado, se lidos pela IA | Aba do navegador do advogado, que os copia para o site da Receita ou do TJSP | Até fechar a aba |
| Andamento das certidões emitidas no site do órgão (código do pedido, portal, horário em que o site foi aberto e o que foi marcado; sem dados do consultado) | Navegador do advogado | Últimos 20 pedidos |
| PDF das certidões | S3 | Apagado logo depois do envio; uma regra do bucket apaga o que sobrar em 3 dias |
| Fila de pedidos | SQS | No máximo 1 dia |
| Logs técnicos | CloudWatch | 30 dias; os eventos registrados não incluem CPF/CNPJ nem e-mail |

- O que guardamos fica na região de São Paulo; o banco tem recuperação para um ponto no tempo (PITR) ligada.
- **Transferência internacional:** só a leitura de documento com IA, que é opcional, pode ser processada fora do
  Brasil. A tela avisa antes do envio, e digitar o CPF ou CNPJ evita a transferência.

## Entrega contínua

- **Sem chaves guardadas:** o GitHub assume uma role na AWS por OIDC, presa a este repositório e ao
  ambiente de produção; a credencial dura só o deploy.
- **Aprovação manual** em todo deploy de produção.
- **Verificações a cada push:** testes (incluindo concorrência), análise de vulnerabilidades em
  dependências e no código, validação e varredura da infraestrutura como código, busca de segredos e
  CodeQL.

## Monitoramento

Alarmes no CloudWatch avisam o operador por e-mail quando há erros na aplicação, mensagens na fila de
erros, portais falhando, o limite de consultas sendo atingido, leituras de documento falhando ou o token da IA
perto do vencimento.
