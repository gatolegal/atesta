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
