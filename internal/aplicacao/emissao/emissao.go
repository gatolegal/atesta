// Package emissao orquestra a emissão de certidões nos conectores ativos do
// advogado e o envio consolidado por e-mail.
//
// Fluxo: Solicitar (grava o pedido) → um captcha por vez (captcha.go: emite na
// hora e grava cada resultado) → fila → Processar (trabalhador assíncrono:
// emite os conectores sem captcha em paralelo e envia um único e-mail).
package emissao

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/gatolegal/atesta/internal/aplicacao"
	"github.com/gatolegal/atesta/internal/dominio/advogado"
	"github.com/gatolegal/atesta/internal/dominio/certidao"
	"github.com/gatolegal/atesta/internal/dominio/consultado"
	"github.com/gatolegal/atesta/internal/dominio/pedido"
)

// LimiteAnexosPorEmail fica abaixo dos 40 MB do SES considerando o base64 (+33%).
const LimiteAnexosPorEmail = 25 << 20

var (
	ErrSemConectoresAtivos = errors.New("nenhum conector ativo no seu perfil")
	// ErrMuitasChamadas protege os portais (e o IP do Atesta, que é de todos
	// os clientes) contra uso em loop por uma conta.
	ErrMuitasChamadas = errors.New("muitas consultas aos portais; aguarde alguns minutos")
)

const (
	// Por advogado em cada portal. Uma certidão gasta 2 (buscar o captcha e
	// emitir): cabem 30 por hora, menos as trocas de imagem e os erros.
	LimiteChamadasPortais = 60
	JanelaChamadasPortais = time.Hour
)

// Servico reúne as dependências da emissão.
type Servico struct {
	Catalogo      *aplicacao.Catalogo
	Pedidos       aplicacao.RepositorioPedidos
	Advogados     aplicacao.RepositorioAdvogados
	Armazenamento aplicacao.Armazenamento
	Fila          aplicacao.FilaPedidos
	Mensageiro    aplicacao.Mensageiro
	Limitador     aplicacao.LimitadorTaxa
	Agora         aplicacao.Relogio
	NovoID        aplicacao.GeradorID
	Log           *slog.Logger
	URLBase       string        // link do pedido no e-mail
	Tentativas    int           // por conector, para ErrPortalIndisponivel
	Espera        time.Duration // base do backoff exponencial
}

// permitir conta uma consulta do advogado a um portal.
func (s *Servico) permitir(ctx context.Context, adv advogado.Advogado, conector string) error {
	ok, err := s.Limitador.Permitir(ctx, "portais:"+adv.ID+":"+conector, LimiteChamadasPortais, JanelaChamadasPortais)
	if err != nil {
		return fmt.Errorf("limitador: %w", err)
	}
	if !ok {
		// Vira métrica e alarme (infra/prod/observabilidade.tf): mostra se o
		// limite está barrando uso legítimo e precisa subir.
		s.Log.WarnContext(ctx, "limite de consultas aos portais atingido", "evento", "limite_portais", "advogado", adv.ID, "conector", conector)
		return ErrMuitasChamadas
	}
	return nil
}

// Solicitar grava o pedido. Sem captcha pendente, ele já vai para a fila; com
// captcha, só depois que o advogado responder ou pular o último.
func (s *Servico) Solicitar(ctx context.Context, adv advogado.Advogado, documento string) (*pedido.Pedido, error) {
	c, err := consultado.Novo(documento)
	if err != nil {
		return nil, err
	}
	conectores := s.Catalogo.Ativos(adv.ConectoresAtivos)
	if len(conectores) == 0 {
		return nil, ErrSemConectoresAtivos
	}
	if err := s.permitir(ctx, adv, "pedidos"); err != nil {
		return nil, err
	}
	codigos := make([]string, len(conectores))
	for i, conector := range conectores {
		codigos[i] = conector.Codigo()
	}
	p, err := pedido.Novo(s.NovoID(), adv.ID, c, codigos, s.Agora())
	if err != nil {
		return nil, err
	}
	for _, conector := range conectores {
		if seletivo, ok := conector.(aplicacao.ConectorSeletivo); ok {
			if err := seletivo.Aceita(c); err != nil {
				s.registrarFalha(ctx, p, conector.Codigo(), err)
				continue
			}
		}
		if conector.Desafio() == aplicacao.EmissaoNoPortal {
			if err := p.EncaminharAoPortal(conector.Codigo()); err != nil {
				return nil, err
			}
		}
	}
	if err := s.salvarEPublicar(ctx, p); err != nil {
		return nil, err
	}
	s.Log.InfoContext(ctx, "pedido criado", "pedido", p.ID, "conectores", len(codigos))
	return p, nil
}

// Processar é chamado pelo trabalhador (uma ou mais vezes por pedido: a fila
// entrega "ao menos uma vez"). É idempotente.
func (s *Servico) Processar(ctx context.Context, pedidoID string) error {
	p, err := s.Pedidos.Buscar(ctx, pedidoID)
	if err != nil {
		return fmt.Errorf("buscar pedido %s: %w", pedidoID, err)
	}
	if p.EnviadoEm != nil {
		return nil
	}

	if pendentes := p.Pendentes(); len(pendentes) > 0 {
		if err := s.emitirPendentes(ctx, p, pendentes); err != nil {
			return err
		}
		if err := s.Pedidos.Salvar(ctx, p); err != nil {
			return fmt.Errorf("salvar emissões: %w", err)
		}
	}
	return s.enviar(ctx, p)
}

// Listar devolve os pedidos recentes do advogado.
func (s *Servico) Listar(ctx context.Context, adv advogado.Advogado, limite int) ([]*pedido.Pedido, error) {
	return s.Pedidos.ListarPorAdvogado(ctx, adv.ID, limite)
}

// Buscar devolve o pedido só se pertencer ao advogado (sem revelar que existe).
func (s *Servico) Buscar(ctx context.Context, adv advogado.Advogado, id string) (*pedido.Pedido, error) {
	p, err := s.Pedidos.Buscar(ctx, id)
	if err != nil {
		return nil, err
	}
	if !p.PertenceA(adv.ID) {
		return nil, aplicacao.ErrNaoEncontrado
	}
	return p, nil
}

type resultado struct {
	codigo string
	cert   certidao.Certidao
	err    error
}

func (s *Servico) emitirPendentes(ctx context.Context, p *pedido.Pedido, pendentes []string) error {
	resultados := make([]resultado, len(pendentes))
	var wg sync.WaitGroup
	for i, codigo := range pendentes {
		wg.Go(func() {
			resultados[i] = s.emitirComRetentativa(ctx, p.Consultado, codigo)
		})
	}
	wg.Wait()

	for _, r := range resultados {
		if r.err != nil {
			s.registrarFalha(ctx, p, r.codigo, r.err)
			continue
		}
		if err := s.guardar(ctx, p, r.cert); err != nil {
			return err
		}
	}
	return nil
}

func (s *Servico) emitirComRetentativa(ctx context.Context, c consultado.Consultado, codigo string) resultado {
	conector, ok := s.Catalogo.Buscar(codigo)
	if !ok {
		return resultado{codigo: codigo, err: errors.New("conector não está mais disponível")}
	}
	if conector.Desafio() != aplicacao.SemDesafio {
		// Só acontece se o pedido foi gravado sem passar pelo captcha.
		return resultado{codigo: codigo, err: aplicacao.ErrDesafioInvalido}
	}
	var err error
	for tentativa := range max(s.Tentativas, 1) {
		if tentativa > 0 {
			select {
			case <-ctx.Done():
				return resultado{codigo: codigo, err: ctx.Err()}
			case <-time.After(s.Espera << (tentativa - 1)):
			}
		}
		var cert certidao.Certidao
		cert, err = conector.Emitir(ctx, c, aplicacao.RespostaDesafio{})
		if err == nil {
			return resultado{codigo: codigo, cert: cert}
		}
		if !errors.Is(err, aplicacao.ErrPortalIndisponivel) {
			break
		}
	}
	return resultado{codigo: codigo, err: err}
}

func (s *Servico) guardar(ctx context.Context, p *pedido.Pedido, cert certidao.Certidao) error {
	chave := "pedidos/" + p.ID + "/" + cert.Conector + ".pdf"
	if err := s.Armazenamento.Guardar(ctx, chave, cert.Conteudo, "application/pdf"); err != nil {
		return fmt.Errorf("guardar certidão %s: %w", cert.Conector, err)
	}
	s.Log.InfoContext(ctx, "emissao", "evento", "emissao", "pedido", p.ID, "conector", cert.Conector, "situacao", pedido.Emitida)
	return p.RegistrarEmissao(cert.Conector, chave)
}

func (s *Servico) registrarFalha(ctx context.Context, p *pedido.Pedido, codigo string, err error) {
	s.Log.WarnContext(ctx, "emissao", "evento", "emissao", "pedido", p.ID, "conector", codigo, "situacao", pedido.Falhou, "erro", err)
	_ = p.RegistrarFalha(codigo, motivo(err))
}

// motivo traduz o erro para o advogado sem expor detalhes internos (endereço,
// DNS, status HTTP), que ficam só no log.
func motivo(err error) string {
	switch {
	case errors.Is(err, aplicacao.ErrDadosRecusados):
		return err.Error() // traz a explicação do portal
	case errors.Is(err, aplicacao.ErrPortalIndisponivel):
		return aplicacao.ErrPortalIndisponivel.Error()
	case errors.Is(err, aplicacao.ErrDesafioInvalido):
		return "o portal exige captcha; emita novamente pela tela do Atesta"
	default:
		return "erro inesperado ao emitir; tente novamente mais tarde"
	}
}

// enviar manda o e-mail consolidado (dividido se os anexos passarem do
// limite) e apaga os arquivos. Ordem "enviar → gravar": se a gravação falhar,
// a fila repete e o advogado pode receber o e-mail duas vezes, mas nunca zero.
func (s *Servico) enviar(ctx context.Context, p *pedido.Pedido) error {
	anexos, chaves, err := s.carregarAnexos(ctx, p)
	if err != nil {
		return err
	}
	destinatario, err := s.destinatario(ctx, p)
	if err != nil {
		return err
	}

	partes := dividir(anexos, LimiteAnexosPorEmail)
	for i, parte := range partes {
		m := s.montarEmail(p, destinatario, parte, i+1, len(partes))
		if err := s.Mensageiro.Enviar(ctx, m); err != nil {
			return fmt.Errorf("enviar e-mail do pedido %s: %w", p.ID, err)
		}
	}
	if err := p.MarcarEnviado(s.Agora()); err != nil {
		return err
	}
	if err := s.Pedidos.Salvar(ctx, p); err != nil {
		return fmt.Errorf("marcar pedido %s como enviado: %w", p.ID, err)
	}
	if err := s.Armazenamento.Apagar(ctx, chaves...); err != nil {
		// O lifecycle do bucket apaga depois; não vale reenviar o e-mail por isso.
		s.Log.WarnContext(ctx, "falha ao apagar certidões", "pedido", p.ID, "erro", err)
	}
	s.Log.InfoContext(ctx, "pedido enviado", "pedido", p.ID, "emails", len(partes))
	return nil
}

func (s *Servico) carregarAnexos(ctx context.Context, p *pedido.Pedido) ([]aplicacao.Anexo, []string, error) {
	var anexos []aplicacao.Anexo
	var chaves []string
	for _, e := range p.Emissoes {
		if e.Situacao != pedido.Emitida {
			continue
		}
		conteudo, err := s.Armazenamento.Ler(ctx, e.Arquivo)
		if err != nil {
			return nil, nil, fmt.Errorf("ler certidão %s: %w", e.Conector, err)
		}
		chaves = append(chaves, e.Arquivo)
		anexos = append(anexos, aplicacao.Anexo{
			Nome:     nomeAnexo(e.Conector, p.Consultado),
			Tipo:     "application/pdf",
			Conteudo: conteudo,
		})
	}
	return anexos, chaves, nil
}

// destinatario lê o e-mail do perfil no momento do envio.
func (s *Servico) destinatario(ctx context.Context, p *pedido.Pedido) (string, error) {
	adv, err := s.Advogados.BuscarPorID(ctx, p.AdvogadoID)
	if err != nil {
		return "", fmt.Errorf("buscar advogado do pedido %s: %w", p.ID, err)
	}
	return adv.Email, nil
}

func nomeAnexo(conector string, c consultado.Consultado) string {
	return path.Base(conector + "-" + c.Documento.Numero() + ".pdf")
}

// dividir agrupa os anexos em e-mails que respeitam o limite. Um anexo maior
// que o limite vai sozinho (o SES recusa; o erro aparece no log e na DLQ).
func dividir(anexos []aplicacao.Anexo, limite int) [][]aplicacao.Anexo {
	partes := [][]aplicacao.Anexo{nil}
	tamanho := 0
	for _, a := range anexos {
		atual := len(partes) - 1
		if tamanho+len(a.Conteudo) > limite && len(partes[atual]) > 0 {
			partes = append(partes, nil)
			atual++
			tamanho = 0
		}
		partes[atual] = append(partes[atual], a)
		tamanho += len(a.Conteudo)
	}
	return partes
}

func (s *Servico) montarEmail(p *pedido.Pedido, para string, anexos []aplicacao.Anexo, parte, total int) aplicacao.Mensagem {
	emitidas, falhas, noPortal := 0, 0, 0
	var linhas strings.Builder
	for _, e := range p.Emissoes {
		nome, observacao := e.Conector, ""
		if c, ok := s.Catalogo.Buscar(e.Conector); ok {
			nome, observacao = c.Nome(), aplicacao.Observacao(c)
		}
		switch e.Situacao {
		case pedido.Emitida:
			emitidas++
			fmt.Fprintf(&linhas, "  [OK]    %s (anexo)\n", nome)
			if observacao != "" {
				fmt.Fprintf(&linhas, "          Atenção: %s\n", observacao)
			}
		case pedido.Pulada:
			fmt.Fprintf(&linhas, "  [PULADA] %s: você preferiu não emitir\n", nome)
		case pedido.NoPortal:
			noPortal++
			fmt.Fprintf(&linhas, "  [NO PORTAL] %s: não vem neste e-mail. Se ainda não emitiu, use o link:\n          %s/pedidos/%s\n", nome, s.URLBase, p.ID)
		default:
			falhas++
			fmt.Fprintf(&linhas, "  [FALHA] %s: %s\n", nome, e.Motivo)
		}
	}
	doc := p.Consultado.Documento
	assunto := fmt.Sprintf("Certidões de %s: %d emitida(s)", doc.Mascarado(), emitidas)
	if falhas > 0 {
		assunto += fmt.Sprintf(", %d falha(s)", falhas)
	}
	if noPortal > 0 {
		assunto += fmt.Sprintf(", %d no site do tribunal", noPortal)
	}
	if total > 1 {
		assunto += fmt.Sprintf(" (parte %d de %d)", parte, total)
	}
	texto := fmt.Sprintf("Resultado do pedido de certidões para o %s %s, solicitado em %s.\n\n%s",
		doc.Tipo(), doc.Formatado(), p.CriadoEm.In(fusoBrasilia).Format("02/01/2006 às 15:04"), linhas.String())
	if emitidas > 0 {
		texto += "\nAs certidões estão anexadas a este e-mail. O Atesta não guarda cópias: os arquivos já foram apagados dos nossos servidores.\n"
	}
	return aplicacao.Mensagem{Para: para, Assunto: assunto, Texto: texto, Anexos: anexos}
}

var fusoBrasilia = time.FixedZone("BRT", -3*60*60)
