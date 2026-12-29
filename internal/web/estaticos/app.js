// Atesta: comportamento mínimo, sem dependências. A página funciona sem JS;
// isto só tira cliques: máscara do documento, áudio, troca automática do
// captcha perto de expirar, envio no último caractere e bloqueio de envio duplo.
(function () {
  "use strict";

  function mascararDocumento(valor) {
    var v = valor.toUpperCase().replace(/[^0-9A-Z]/g, "").slice(0, 14);
    if (v.length <= 11 && /^[0-9]*$/.test(v)) {
      return v.replace(/^(\d{3})(\d)/, "$1.$2").replace(/^(\d{3})\.(\d{3})(\d)/, "$1.$2.$3").replace(/\.(\d{3})(\d)/, ".$1-$2");
    }
    return v.replace(/^(\w{2})(\w)/, "$1.$2").replace(/^(\w{2})\.(\w{3})(\w)/, "$1.$2.$3")
      .replace(/^(\w{2})\.(\w{3})\.(\w{3})(\w)/, "$1.$2.$3/$4").replace(/\/(\w{4})(\w)/, "/$1-$2");
  }

  document.querySelectorAll("[data-mascara-documento]").forEach(function (campo) {
    campo.addEventListener("input", function () { campo.value = mascararDocumento(campo.value); });
  });

  // O token do captcha do TST vale 60 s: troca a imagem se estiver perto de expirar.
  var MARGEM_MS = 20000;

  // "automatica" = ninguém pediu a troca: não pode apagar o que a pessoa
  // começou a digitar enquanto a imagem nova vinha.
  function trocarCaptcha(bloco, comAudio, automatica) {
    var url = bloco.getAttribute("data-desafio") + (comAudio ? "?audio" : "");
    return fetch(url, { headers: { Accept: "application/json" }, credentials: "same-origin" })
      .then(function (r) { if (!r.ok) { throw new Error("captcha indisponível"); } return r.json(); })
      .then(function (d) {
        if (automatica && bloco.querySelector("input[name=resposta]").value !== "") { return; }
        bloco.querySelector("img.captcha").src = d.imagem;
        bloco.querySelector("input[name=token]").value = d.token;
        bloco.setAttribute("data-expira", d.expiraEm);
        agendarTroca(bloco);
        var audio = bloco.querySelector("audio");
        if (audio && d.audio) { audio.src = d.audio; audio.hidden = false; }
        var campo = bloco.querySelector("input[name=resposta]");
        campo.value = "";
        campo.focus();
      })
      .catch(function () { /* mantém a imagem atual; o envio mostrará o erro */ });
  }

  function expirando(bloco) {
    return Number(bloco.getAttribute("data-expira")) - Date.now() < MARGEM_MS;
  }

  // Tela aberta e parada: troca a imagem ao expirar. Para depois de algumas
  // vezes, para uma aba esquecida não ficar consultando o portal.
  var MAX_TROCAS = 3;
  function agendarTroca(bloco) {
    clearTimeout(Number(bloco.getAttribute("data-temporizador")));
    var falta = Number(bloco.getAttribute("data-expira")) - Date.now();
    if (!(falta > 0)) { return; }
    var trocas = Number(bloco.getAttribute("data-trocas"));
    var temporizador = setTimeout(function () {
      var audio = bloco.querySelector("audio");
      var ouvindo = audio && !audio.hidden;
      if (trocas < MAX_TROCAS && !document.hidden && !ouvindo && bloco.querySelector("input[name=resposta]").value === "") {
        bloco.setAttribute("data-trocas", trocas + 1);
        trocarCaptcha(bloco, false, true);
      }
    }, falta);
    bloco.setAttribute("data-temporizador", temporizador);
  }

  document.querySelectorAll("[data-desafio]").forEach(function (bloco) {
    var trocar = bloco.querySelector("[data-trocar]");
    if (trocar) { trocar.addEventListener("click", function () { trocarCaptcha(bloco); }); }
    var ouvir = bloco.querySelector("[data-ouvir]");
    if (ouvir) {
      // O áudio pesa ~470 KB: só é baixado aqui, junto com um captcha novo.
      ouvir.addEventListener("click", function () {
        trocarCaptcha(bloco, true).then(function () {
          var audio = bloco.querySelector("audio");
          if (audio && audio.src) { audio.play().catch(function () { /* o usuário toca no player */ }); }
        });
      });
    }
    var campo = bloco.querySelector("input[name=resposta]");
    campo.addEventListener("focus", function () { if (expirando(bloco) && campo.value === "") { trocarCaptcha(bloco, false, true); } });
    // Último caractere digitado: segue sozinho para a próxima verificação.
    var tamanho = Number(bloco.getAttribute("data-caracteres"));
    var enviado = false;
    campo.addEventListener("input", function () {
      if (!enviado && tamanho > 0 && campo.value.trim().length === tamanho && bloco.requestSubmit) {
        enviado = true;
        bloco.requestSubmit();
      }
    });
    agendarTroca(bloco);
  });

  // "Voltar" restaura a tela já enviada, com um captcha usado: busca a atual.
  // replace (GET), não reload: a tela pode ser a resposta de um POST.
  window.addEventListener("pageshow", function (e) {
    if (e.persisted && document.querySelector("[data-desafio]")) { location.replace(location.pathname); }
  });

  // Leitura de documento: a foto é reduzida aqui (celular gera arquivos de
  // vários MB) e o que a IA leu só preenche o campo; quem confirma é a pessoa.
  var MAX_LADO = 1800;
  function reduzir(arquivo) {
    if (arquivo.type === "application/pdf") { return Promise.resolve(arquivo); }
    return createImageBitmap(arquivo).then(function (img) {
      var escala = Math.min(1, MAX_LADO / Math.max(img.width, img.height));
      var tela = document.createElement("canvas");
      tela.width = Math.round(img.width * escala);
      tela.height = Math.round(img.height * escala);
      tela.getContext("2d").drawImage(img, 0, 0, tela.width, tela.height);
      return new Promise(function (ok, erro) {
        tela.toBlob(function (b) { if (b) { ok(b); } else { erro(new Error("imagem")); } }, "image/jpeg", 0.85);
      });
    });
  }

  function chave(campo, documento) { return campo + ":" + documento.toUpperCase().replace(/[^0-9A-Z]/g, ""); }

  document.querySelectorAll("[data-ler-documento]").forEach(function (bloco) {
    var arquivo = bloco.querySelector("input[type=file]");
    var aviso = bloco.querySelector("[role=status]");
    var campo = document.getElementById("documento");
    bloco.hidden = false;
    // Com o arquivo ainda no campo, escolhê-lo de novo não dispara "change".
    function liberarMesmoArquivo() { arquivo.value = ""; }
    function avisar(texto, classe) { aviso.textContent = texto; aviso.className = classe; }

    arquivo.addEventListener("change", function () {
      if (!arquivo.files[0]) { avisar("", ""); return; }
      var antes = campo.value, cancelar = new AbortController();
      // Um documento por vez: o campo de arquivo trava até a leitura acabar, e o
      // de digitar continua livre. Sem aria-busy: ele calaria o aviso em leitores de tela.
      var focado = document.activeElement === arquivo;
      arquivo.disabled = true;
      avisar("Preparando o documento…", "lendo");
      aviso.scrollIntoView({ block: "nearest" });
      var prazos = [
        setTimeout(function () { avisar("Ainda lendo. Pode levar até 30 segundos; se preferir, digite o número abaixo.", "lendo"); }, 8000),
        setTimeout(function () { cancelar.abort(); }, 40000)
      ];
      reduzir(arquivo.files[0])
        .catch(function () { throw new Error("Não foi possível abrir a imagem. Envie outra ou digite abaixo."); })
        .then(function (corpo) {
          var limite = Number(bloco.getAttribute("data-limite"));
          if (corpo.size > limite) { throw new Error("O arquivo passa de " + Math.floor(limite / 1048576) + " MB. Envie uma foto ou digite abaixo."); }
          avisar("A IA está lendo o documento…", "lendo");
          return fetch(bloco.getAttribute("data-ler-documento"), { method: "POST", body: corpo, credentials: "same-origin", signal: cancelar.signal });
        })
        .then(function (r) { return r.json(); })
        .then(function (d) {
          if (d.erro) { throw new Error(d.erro); }
          var titular = d.nome ? " Titular: " + d.nome + "." : "";
          if (!d.documento) { // ex.: RG antigo, sem CPF
            avisar("Não encontramos um CPF ou CNPJ válido." + titular + " Digite o número abaixo.", "aviso");
            liberarMesmoArquivo();
            return;
          }
          if (campo.value !== antes) { avisar("Lemos " + d.documento + ", mas mantivemos o que você digitou." + titular, "aviso"); return; }
          campo.value = d.documento;
          // Só nesta aba, para a emissão no site do órgão.
          // Campo que não veio apaga o de uma leitura anterior do mesmo CPF.
          ["nome", "rg", "mae", "nascimento"].forEach(function (c) {
            if (d[c]) { sessionStorage.setItem(chave(c, d.documento), d[c]); } else { sessionStorage.removeItem(chave(c, d.documento)); }
          });
          avisar("Confira com o documento antes de emitir: " + d.documento + "." + titular + (d.rg ? " RG: " + d.rg + "." : "") +
            (d.mae ? " Mãe: " + d.mae + "." : "") + (d.nascimento ? " Nascimento: " + d.nascimento + "." : ""), "sucesso");
        })
        .catch(function (e) {
          // Só os erros criados aqui têm texto para a pessoa; os do navegador, não.
          avisar(e.constructor === Error ? e.message : "A leitura falhou. Digite o CPF ou CNPJ abaixo.", "aviso");
          liberarMesmoArquivo();
        })
        .then(function () {
          prazos.forEach(clearTimeout);
          arquivo.disabled = false;
          // Travar tira o foco do campo: devolve, se a pessoa não foi para outro lugar.
          if (focado && document.activeElement === document.body) { arquivo.focus(); }
        });
    });
  });

  document.querySelectorAll("form[data-documento]").forEach(function (form) {
    var nome = form.querySelector("[data-nome]");
    if (nome.value === "") { nome.value = sessionStorage.getItem(chave("nome", form.getAttribute("data-documento"))) || ""; }
  });

  // Cópia síncrona: o link abre outra aba no mesmo toque, e a API assíncrona
  // falha quando esta página perde o foco.
  function copiar(texto) {
    var area = document.createElement("textarea"), foco = document.activeElement, ok = false;
    area.value = texto;
    area.readOnly = true; // não abre o teclado do celular
    area.className = "fora-da-tela";
    document.body.appendChild(area);
    area.select();
    area.setSelectionRange(0, texto.length);
    try { ok = document.execCommand("copy"); } catch (e) { /* o texto está na tela */ }
    area.remove();
    if (foco) { foco.focus({ preventScroll: true }); }
    return ok;
  }

  document.querySelectorAll("[data-com-js]").forEach(function (e) { e.hidden = false; });
  document.querySelectorAll("[data-sem-js]").forEach(function (e) { e.hidden = true; });
  document.querySelectorAll("[data-lido]").forEach(function (botao) {
    var campo = botao.getAttribute("data-lido"), valor = sessionStorage.getItem(chave(campo, botao.getAttribute("data-de")));
    if (!valor) { return; } // a IA não leu: a pessoa digita no site
    botao.setAttribute("data-copiar", valor);
    botao.textContent = "Copiar " + botao.getAttribute("data-rotulo") + ": " + valor;
    botao.hidden = false;
  });
  document.querySelectorAll("[data-copiar]").forEach(function (alvo) {
    alvo.addEventListener("click", function () {
      var texto = alvo.getAttribute("data-copiar"), rotulo = alvo.getAttribute("data-rotulo");
      alvo.closest(".portal").querySelector("[data-copiado]").textContent = copiar(texto)
        ? "Copiado (" + rotulo + "): " + texto
        : "Não foi possível copiar. Digite no site: " + texto;
    });
  });

  // O que o advogado já abriu, copiou e emitiu em cada portal. O Atesta não vê o
  // site do órgão: "emitida" é a pessoa quem diz. Fica só neste aparelho, com o
  // código do pedido e sem dados do consultado, para valer ao voltar à página.
  var MAX_PEDIDOS = 20;
  function lerMarcas() {
    try { return JSON.parse(localStorage.getItem("emissoes")) || {}; } catch (e) { return {}; }
  }
  function gravarMarcas(pedido, marcas) {
    var todas = lerMarcas();
    delete todas[pedido]; // volta para o fim: os mais antigos saem primeiro
    todas[pedido] = marcas;
    Object.keys(todas).slice(0, -MAX_PEDIDOS).forEach(function (p) { delete todas[p]; });
    try { localStorage.setItem("emissoes", JSON.stringify(todas)); } catch (e) { /* vale até sair da página */ }
  }

  document.querySelectorAll("[data-pedido]").forEach(function (secao) {
    var pedido = secao.getAttribute("data-pedido"), marcas = lerMarcas()[pedido] || {};
    var cartoes = Array.from(secao.querySelectorAll("[data-portal]"));
    function marca(cartao) {
      var codigo = cartao.getAttribute("data-portal");
      var m = marcas[codigo] || (marcas[codigo] = {});
      m.cliques = m.cliques || []; // registro gravado por outra versão da página
      return m;
    }
    function mostrar() {
      var feitas = 0;
      cartoes.forEach(function (cartao) {
        var m = marca(cartao);
        if (m.feita) { feitas++; }
        cartao.classList.toggle("feita", !!m.feita);
        cartao.classList.toggle("aberta", !m.feita && !!m.aberta);
        cartao.querySelector("[data-estado]").textContent = m.feita ? "✓ Emitida" : m.aberta ? "Site aberto" : "A emitir";
        cartao.querySelector("[data-concluir]").textContent = m.feita ? "Desfazer: ainda não emiti" : "Já emiti esta certidão";
        cartao.querySelectorAll("[data-rotulo]").forEach(function (b) {
          b.classList.toggle("clicado", m.cliques.indexOf(b.getAttribute("data-rotulo")) >= 0);
        });
      });
      secao.querySelector("[data-progresso]").textContent = feitas === cartoes.length
        ? "Todas emitidas." : feitas + " de " + cartoes.length + (feitas === 1 ? " emitida" : " emitidas");
    }
    function salvar() { gravarMarcas(pedido, marcas); mostrar(); }
    // Fechar o cartão de cima desloca a página: traz o título de volta à tela.
    function trazer(cartao) {
      var topo = cartao.querySelector("summary").getBoundingClientRect().top;
      if (topo < 0 || topo > window.innerHeight * 0.7) { cartao.querySelector("summary").scrollIntoView(); }
    }
    // Navegador antigo ignora o name de <details>: fecha os outros aqui.
    function abrir(cartao) {
      cartoes.forEach(function (c) { c.open = c === cartao; });
      trazer(cartao);
    }
    function abriuSite(cartao) {
      var m = marca(cartao);
      m.aberta = Date.now();
      salvar();
    }
    cartoes.forEach(function (cartao, i) {
      cartao.querySelector("summary").addEventListener("click", function (e) {
        e.preventDefault();
        if (cartao.open) { cartao.open = false; } else { abrir(cartao); }
      });
      cartao.addEventListener("submit", function () { abriuSite(cartao); });
      cartao.querySelectorAll("[data-rotulo]").forEach(function (b) {
        b.addEventListener("click", function () {
          var m = marca(cartao), rotulo = b.getAttribute("data-rotulo");
          if (m.cliques.indexOf(rotulo) < 0) { m.cliques.push(rotulo); }
          if (b.href) { abriuSite(cartao); } else { salvar(); }
        });
      });
      var concluir = cartao.querySelector("[data-concluir]");
      concluir.hidden = false;
      concluir.addEventListener("click", function () {
        var m = marca(cartao);
        m.feita = !m.feita;
        salvar();
        if (!m.feita) { return; }
        // Segue para a próxima que falta, a partir desta.
        var proxima = cartoes.slice(i + 1).concat(cartoes.slice(0, i)).find(function (c) { return !marca(c).feita; });
        cartao.open = false;
        if (proxima) { abrir(proxima); }
        (proxima || cartao).querySelector("summary").focus({ preventScroll: true });
      });
    });
    mostrar();
    // O celular pode recarregar a página na volta: reabre onde a pessoa parou.
    var ultima = cartoes.filter(function (c) { return marca(c).aberta && !marca(c).feita; })
      .sort(function (a, b) { return marca(b).aberta - marca(a).aberta; })[0];
    if (ultima) { abrir(ultima); }
  });

  // Caixa "todos": acompanha as outras (traço = só algumas marcadas). Não tem
  // name: não vai no envio, e nada muda até a pessoa salvar.
  document.querySelectorAll("[data-marcar-todos]").forEach(function (todos) {
    var form = todos.form, caixas = Array.from(form.querySelectorAll("input[name=conector]"));
    function acompanhar() {
      var marcadas = caixas.filter(function (c) { return c.checked; }).length;
      todos.checked = marcadas > 0 && marcadas === caixas.length;
      todos.indeterminate = marcadas > 0 && marcadas < caixas.length;
    }
    todos.addEventListener("change", function () {
      caixas.forEach(function (c) { c.checked = todos.checked; });
      acompanhar();
    });
    form.addEventListener("change", acompanhar);
    window.addEventListener("pageshow", acompanhar); // "Voltar" restaura as caixas
    acompanhar();
  });

  // Pedido em andamento com um formulário na tela: troca só o andamento, para
  // não apagar o nome que o advogado está digitando.
  function atualizarAndamento() {
    setTimeout(function () {
      fetch(location.pathname, { credentials: "same-origin" })
        .then(function (r) { if (!r.ok) { throw new Error("indisponível"); } return r.text(); })
        .then(function (html) {
          var novo = new DOMParser().parseFromString(html, "text/html").getElementById("andamento");
          var atual = document.getElementById("andamento");
          if (!novo || !atual) { return; } // sessão encerrada: não há o que mostrar
          atual.replaceWith(novo);
          if (novo.hasAttribute("data-atualizar")) { atualizarAndamento(); }
        })
        .catch(atualizarAndamento);
    }, 5000);
  }
  if (document.querySelector("#andamento[data-atualizar]")) { atualizarAndamento(); }

  document.querySelectorAll("form[data-enviando]").forEach(function (form) {
    form.addEventListener("submit", function () {
      var botao = form.querySelector("button[type=submit]");
      botao.disabled = true;
      botao.textContent = form.getAttribute("data-enviando");
    });
  });
})();
