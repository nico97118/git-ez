let active = 0;
const controllers = [];
const partSections = [...document.querySelectorAll(".deckpart")];
const partTabs = [...document.querySelectorAll("[data-part]")];
const template = document.getElementById("part-template");
for (const part of partSections) part.append(template.content.cloneNode(true));

function renderSlide(root, { layout, title, body, section = "" }) {
  const slide = root.querySelector("[data-slide]");
  root.querySelector("[data-section]").textContent = section;
  slide.dataset.layout = layout;
  slide.innerHTML =
    '<header class="slide-heading"><h1>' +
    title +
    '</h1></header><div class="slide-body">' +
    body +
    '</div>';

  const annotation = slide.querySelector(".annotation");
  if (annotation) slide.append(annotation);
  return slide.querySelector(".slide-body");
}

function slideNumber(partIndex, slideIndex) {
  return controllers
    .slice(0, partIndex)
    .reduce((total, part) => total + part.titles.length, slideIndex + 1);
}
function partLabel(index) {
  return partTabs[index]?.textContent.trim() ?? "Conclusion";
}
function bindNavigation(root, part) {
  const jump = root.querySelector("[data-jump]");
  controllers.forEach((chapter, partIndex) => {
    const group = document.createElement("optgroup");
    group.label = partLabel(partIndex);
    chapter.titles.forEach((title, slideIndex) => {
      const number = slideNumber(partIndex, slideIndex);
      const option = new Option(`${number}. ${title}`, number);
      option.dataset.partIndex = partIndex;
      option.dataset.slideIndex = slideIndex;
      group.append(option);
    });
    jump.append(group);
  });
  jump.onchange = () => {
    const selected = jump.selectedOptions[0];
    const partIndex = Number(selected.dataset.partIndex);
    const slideIndex = Number(selected.dataset.slideIndex);
    if (partIndex === active) {
      part.go(slideIndex);
    } else {
      switchPart(partIndex, slideIndex);
      partSections[partIndex]
        .querySelector("[data-jump]")
        .focus({ preventScroll: true });
    }
  };
  root.querySelector("[data-prev]").onclick = () =>
    part.go(Number(jump.selectedOptions[0].dataset.slideIndex) - 1);
  root.querySelector("[data-next]").onclick = () =>
    part.go(Number(jump.selectedOptions[0].dataset.slideIndex) + 1);
  root.querySelector("[data-reset]").onclick = part.reset;
}
function updateGlobal(k, n) {
  const number = slideNumber(k, n);
  partSections[k].querySelector("[data-jump]").value = number;
  document.getElementById("globalcount").textContent =
    number +
    " / " +
    controllers.reduce((total, part) => total + part.titles.length, 0);
}
function switchPart(k, slideIndex = 0) {
  if (k < 0 || k >= controllers.length) return;
  controllers[active]?.stop();
  active = k;
  partSections.forEach((el, i) => (el.hidden = i !== k));
  partTabs.forEach((el, i) => el.setAttribute("aria-current", String(i === k)));
  controllers[k].go(slideIndex);
}
{
  const root = document.querySelector("#part0");
  const slides = [
    {
      title: "git-ez",
      body: ["Résolution de conflits Git assistée par un LLM"],
    },
    {
      title: "Au-delà des conflits Git.",
      body: [
        "Et si l’IA nous aidait à intégrer du code plutôt qu’à en écrire toujours plus ?",
      ],
      note: "Ouvrir sur le travail d’intégration de code. Garder git-ez pour après l’exemple C.",
    },
    {
      title: "Ça ne devait prendre que cinq minutes.",
      body: [
        "`git rebase upstream/main` — conflits parser.c, network.c, config.c. C’était il y a deux heures.",
      ],
      note: "Demander qui a déjà lancé un rebase vendredi à 17 h. Terminal fictif.",
    },
    {
      title: "Et le mois prochain, on recommence.",
      body: [
        "Maintenance de forks, backports, rebases complexes, intégrations quotidiennes. Un conflit résolu aujourd’hui. Le prochain dans un mois.",
      ],
      note: "Prendre le cas d’un fork FreeBSD : un correctif arrive en amont et il faut le réintégrer sans perdre les changements du fork.",
    },
    {
      title: "Ce que Git détecte",
      body: [
        "Les marqueurs ne sont pas le problème : comprendre ce qu’il faut conserver entre eux.",
      ],
      note: "Git détecte des incompatibilités textuelles, pas les intentions.",
    },
    {
      title: "Deux modifications indépendantes",
      body: [
        "Ancêtre commun :",
        "```c\nchar buf[4096];\n/* Lecture des données */\nreturn parse_data(buf);\n```",
        "main — correctif de sécurité :",
        "```c\nif (!validate_data(buf))\n    return -EINVAL;\nreturn parse_data(buf);\n```",
        "feature — allocation dynamique :",
        "```c\nchar *buf = malloc(capacity);\n/* Allocation et lecture */\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;\n```",
        "Et maintenant, c’est votre problème.",
      ],
      note: "Extraits simplifiés.",
    },
    {
      title: "Le conflit dans parser.c",
      body: [
        "```text\n\u003c\u003c\u003c\u003c\u003c\u003c\u003c HEAD\nif (!validate_data(buf))\n    return -EINVAL;\nreturn parse_data(buf);\n=======\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;\n>>>>>>> feature\n```",
      ],
      note: "Conflit reconstitué, à vérifier expérimentalement.",
    },
    {
      title: "Bonne nouvelle : ça compile.",
      body: [
        "```c\nif (!validate_data(buf))\n    return -EINVAL;\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;\n```",
        "Mauvaise nouvelle : ça fuit.",
      ],
      note: "Faire identifier la fuite par le public avant révélation. Compilation hypothétique.",
    },
    {
      title: "Combiner les deux modifications",
      body: [
        "```c\nif (!validate_data(buf)) {\n    free(buf);\n    return -EINVAL;\n}\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;\n```",
      ],
      note: "Préserver les intentions. Résolution théorique.",
    },
    {
      title: "Et si on déléguait l’investigation ?",
      body: [
        "Explorer l’historique, comprendre le contexte, identifier les interactions, proposer une résolution.",
      ],
      note: "Demander au public quelle partie de l’investigation lui prend le plus de temps.",
    },
    {
      title: "git-ez",
      body: [
        "Un assistant spécialisé dans les intégrations Git. `git ez rebase main`. Comprendre. Résoudre. Vérifier.",
      ],
      note: "Révéler le produit maintenant.",
    },
    {
      title: "Pas de conflit ? Pas de LLM.",
      body: [
        "Git natif → conflit éligible → assistance LLM, contrôles et continuation. Sans conflit : Git uniquement, validation éventuelle.",
      ],
      note: "Une fusion automatique peut introduire une régression. Pas de réparation automatique hors conflit.",
    },
    {
      title: "Utiliser git-ez",
      body: [
        "`git ez merge main`",
        "`git ez rebase main`",
        "`git ez cherry-pick COMMIT`",
        "`git ez resolve`",
      ],
      note: "resolve laisse la continuation native à l’utilisateur.",
    },
    {
      title: "Résolution interactive",
      body: [
        "Analyse → orientation → proposition → validation → accepter, réviser ou arrêter.",
      ],
      note: "Mode interactif par défaut, analyse préalable en lecture seule.",
    },
    {
      title: "Automatiser une intégration",
      body: ["`git ez rebase upstream/main --assume-yes --check 'make test'`"],
      note: "Tâches planifiées, CI, tests, rapports. Contrôles d’intégrité maintenus.",
    },
    {
      title: "Architecture de git-ez",
      body: [
        "CLI/Application → moteur git-ez → interface Resolver → Genkit + LLM.",
      ],
      note: "Expliquer que le moteur contrôle l’indexation et que Git exécute la continuation.",
    },
    {
      title: "Contrôles et validation",
      body: [
        "Contrôles d’intégrité, validation indépendante, revue humaine, vérification finale.",
      ],
      note: "Validation facultative. Pas de garantie sémantique ni de sandbox système pour les commandes du modèle.",
    },
    {
      title: "Mais qu’a réellement fait le LLM ?",
      body: [
        "`git ez audit list`",
        "`git ez audit show`",
        "`git ez audit export --output result.audit`",
        "Requêtes, outils, décisions, résultats.",
      ],
      note: "Rappeler que l’audit est local et peut contenir des informations sensibles.",
    },
    {
      title: "Choix du modèle",
      body: [
        "Ollama local ou endpoint OpenAI-compatible.",
        "`git config ez.provider ollama`",
        "`git config ez.model qwen3:8b`",
        "`git ez probe`",
      ],
      note: "Probe vérifie la compatibilité technique, pas la qualité.",
    },
    {
      title: "On lance un rebase ?",
      body: [
        "On va rejouer le même conflit. La première fois, git-ez applique la proposition automatiquement. La seconde, on examine le diff et on demande une retouche.",
      ],
      note: "Passer au scénario de stock. Inviter le public à repérer ce que la première proposition interactive a oublié.",
    },
  ];
  let index = 0,
    step = 3,
    reveal = false;
  const $ = (id) => root.querySelector(`[data-${id}], #${id}`);
  const esc = (s) =>
    s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  const pre = (s) => "<pre>" + esc(s) + "</pre>";
  const tiles = (a) =>
    '<div class="grid">' +
    a.map((x) => '<div class="tile">' + x + "</div>").join("") +
    "</div>";
  const steps = (items) =>
    '<ol class="steps">' +
    items.map((item) => "<li>" + item + "</li>").join("") +
    "</ol>";
  const line = (x, y, X, Y, c) =>
    '<path d="M' +
    x +
    " " +
    y +
    " L" +
    X +
    " " +
    Y +
    '" stroke="' +
    c +
    '" stroke-width="2" fill="none" stroke-linecap="round"/>';
  const dot = (x, y, c, r = 5) =>
    '<circle cx="' +
    x +
    '" cy="' +
    y +
    '" r="' +
    r +
    '" fill="var(--surface)" stroke="' +
    c +
    '" stroke-width="2"/>';
  const teal = "var(--green)",
    blue = "var(--blue)";
  function graph(month) {
    let out =
      '<svg viewBox="0 0 360 ' +
      (month ? 195 : 180) +
      '" role="img" aria-label="Graphe de commits Git">';
    let xs = month
        ? [22, 61, 100, 139, 178, 217, 256, 295, 334]
        : [25, 75, 125, 175, 225, 275],
      y = month ? 48 : 50,
      r = month ? 5 : 6;
    xs.forEach((x, i) => {
      if (i) out += line(xs[i - 1] + r, y, x - r, y, teal);
      out += dot(x, y, teal, r);
    });
    if (month) {
      out +=
        '<text x="18" y="23" fill="' +
        teal +
        '" font-size="11" font-family="monospace">upstream/main</text><path d="M25.5 51.5 C43 69 36 109 57.5 123.5" stroke="' +
        blue +
        '" stroke-width="2" fill="none"/>';
      xs.slice(1).forEach((x, i) => {
        if (i) out += line(x - 34, 127, x - 5, 127, blue);
        out += dot(x, 127, blue);
      });
      [100, 178, 256].slice(0, step).forEach((x, i) => {
        out +=
          '<path d="M' +
          (x + 3.54) +
          " 51.54 C" +
          (x + 25) +
          " 73 " +
          (x + 14) +
          " 102 " +
          (x + 35.46) +
          ' 123.46" stroke="' +
          teal +
          '" stroke-width="2" fill="none"/><circle cx="' +
          (x + 19.5) +
          '" cy="88" r="9" fill="var(--surface)" stroke="var(--amber)"/><text x="' +
          (x + 19.5) +
          '" y="92" fill="var(--amber)" font-size="12" text-anchor="middle">!</text><path d="M' +
          (x + 39) +
          ' 139 v26" stroke="var(--neutral)" stroke-dasharray="3 4"/><text x="' +
          (x + 39) +
          '" y="180" fill="var(--muted)" font-size="10" text-anchor="middle">Mois ' +
          (i + 1) +
          "</text>";
      });
      out +=
        '<text x="18" y="151" fill="' +
        blue +
        '" font-size="11" font-family="monospace">fork/main</text>';
    } else {
      out +=
        '<path d="M79.24 54.24 C101 76 99 115 119 115 M131 115 H169 M181 115 H219 M229.24 110.76 C252 89 251 54.24 270.76 54.24" stroke="' +
        blue +
        '" stroke-width="2.5" fill="none"/>';
      [125, 175, 225].forEach((x) => (out += dot(x, 115, blue, 6)));
      out +=
        '<text x="289" y="54" fill="' +
        teal +
        '" font-size="12" font-family="monospace">main</text><text x="225" y="150" text-anchor="middle" fill="' +
        blue +
        '" font-size="12" font-family="monospace">feature</text>';
    }
    return out + "</svg>";
  }
  function md(s) {
    if (s.startsWith("```")) return pre(s.split("\n").slice(1, -1).join("\n"));
    return "<p>" + esc(s).replace(/`([^`]+)`/g, "<code>$1</code>") + "</p>";
  }
  function render() {
    const s = slides[index];
    if (active === 0 && controllers[0]) updateGlobal(0, index);
    $("bar").style.width = ((index + 1) / slides.length) * 100 + "%";
    let layout = "code";
    let b = s.body.map(md).join("");
    switch (index) {
      case 0:
        layout = "intro";
        b = `<div class="title-slide">
          <img src="../assets/favicon.svg" alt="" width="96" height="72">
          <p>${esc(s.body[0])}</p>
        </div>`;
        break;
      case 1:
        layout = "intro";
        b = "<h2>" + esc(s.body[0]) + "</h2>" + graph(false);
        break;
      case 2:
        b =
          pre(
            "$ git rebase upstream/main\nCONFLICT (content): Merge conflict in src/parser.c\nCONFLICT (content): Merge conflict in src/network.c\nCONFLICT (content): Merge conflict in src/config.c\nerror: could not apply 8a3f2d1...",
          ) +
          '<h2 class="amber">C’était il y a deux heures.</h2><small class="annotation">Toute ressemblance avec un vendredi à 17 h serait purement fortuite.</small>';
        break;
      case 3:
        layout = "diagram";
        b =
          graph(true) +
          '<nav><button id="replay">Rejouer</button><span>' +
          step +
          ' / 3</span><button id="advance" ' +
          (step === 3 ? "disabled" : "") +
          ">Intégration suivante ›</button></nav>";
        break;
      case 4:
        b =
          pre(
            "<<<<<<< HEAD\nVotre code\n=======\nLe code de quelqu’un d’autre\n>>>>>>> feature",
          ) +
          "<p>Les marqueurs délimitent les lignes en conflit. L’historique aide à comprendre pourquoi elles ont changé.</p>";
        break;
      case 5:
        layout = "comparison";
        b =
          md(s.body[0]) +
          md(s.body[1]) +
          tiles([md(s.body[2]) + md(s.body[3]), md(s.body[4]) + md(s.body[5])]);
        break;
      case 6:
        b =
          pre(
            "$ git rebase main\nCONFLICT (content): Merge conflict in src/parser.c",
          ) +
          md(s.body[0]) +
          '<h2 class="amber">Comment combiner les deux modifications ?</h2><small class="annotation">Extrait reconstitué à des fins pédagogiques.</small>';
        break;
      case 7:
        b =
          pre(
            "if (!validate_data(buf))\n    return -EINVAL;" +
              (reveal ? "  /* Fuite mémoire */" : "") +
              "\n\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;",
          ) +
          '<p class="green">✓ Conflit textuel résolu<br>✓ Compilation réussie (hypothèse)<br>✓ Correctif de sécurité conservé</p>' +
          (reveal
            ? '<h2 class="red">Mauvaise nouvelle : ça fuit.</h2><p class="red">Le tampon n’est pas libéré en cas d’erreur.</p>'
            : '<button id="reveal">Quel est le problème ?</button>');
        break;
      case 8:
        b =
          md(s.body[0]) +
          tiles([
            "✓ Validation préservée",
            "✓ Tampon libéré sur les chemins présentés",
          ]) +
          "<small class='annotation'>Résolution théorique.</small>";
        break;
      case 9:
        layout = "diagram";
        b = steps([
          "Explorer l’historique",
          "Comprendre le contexte",
          "Identifier les interactions",
          "Proposer une résolution",
        ]);
        break;
      case 10:
        b =
          "<p>Un assistant spécialisé dans les intégrations Git.</p>" +
          pre("$ git ez rebase main");
        break;
      case 11:
        layout = "diagram";
        b =
          '<div class="flow">Intégration Git native<br>↓<br>Conflit ?</div>' +
          tiles([
            '<b class="green">Oui, éligible</b><p>Assistance LLM → proposition → contrôles → continuation</p>',
            "<b>Non</b><p>Git uniquement · validation éventuelle</p>",
          ]) +
          '<p class="amber">Une fusion automatique peut néanmoins introduire une régression sémantique.</p>';
        break;
      case 12:
        b = pre(s.body.map((x) => "$ " + x.replace(/`/g, "")).join("\n\n"));
        break;
      case 13:
        layout = "diagram";
        b =
          steps([
            "Analyse · comprendre avant de modifier",
            "Orientation · apporter du contexte",
            "Proposition · examiner le diff",
            "Validation · consulter les contrôles",
          ]) +
          `<ul class="action-options" role="list">
            <li class="green" data-en="Accept">Accepter</li>
            <li class="amber" data-en="Revise">Réviser</li>
            <li class="red" data-en="Stop">Arrêter</li>
          </ul><small class="annotation">Mode interactif par défaut.</small>`;
        break;
      case 14:
        b = pre(
          "$ git ez rebase upstream/main \\\n    --assume-yes \\\n    --check 'make test'",
        );
        break;
      case 15:
        layout = "diagram";
        b = `<svg class="architecture" viewBox="0 0 340 350" role="img" aria-labelledby="architecture-title"
          font-family="system-ui, sans-serif" fill="currentColor" text-anchor="middle">
          <title id="architecture-title">Responsabilités du moteur git-ez, de Git natif et du Resolver</title>
          <rect x="100" y="12" width="140" height="37" rx="4" fill="#8b949e15" stroke="#8b949e"/>
          <text x="170" y="35" font-size="12" font-weight="600">CLI git-ez</text>
          <path d="M170 49 V73" stroke="currentColor" opacity=".6" stroke-width="1.5"/>
          <rect x="17" y="73" width="306" height="105" rx="5" fill="#58a6ff0b" stroke="var(--blue)"/>
          <text x="170" y="94" fill="var(--blue)" font-size="13" font-weight="600">Moteur git-ez</text>
          <g fill="#58a6ff16">
            <rect x="28" y="108" width="136" height="25" rx="3"/>
            <rect x="176" y="108" width="136" height="25" rx="3"/>
            <rect x="28" y="140" width="136" height="25" rx="3"/>
            <rect x="176" y="140" width="136" height="25" rx="3"/>
          </g>
          <g font-size="10">
            <text x="96" y="124">État de l’intégration</text>
            <text x="244" y="124" data-en="Checks">Contrôles</text>
            <text x="96" y="156">Index et continuation</text>
            <text x="244" y="156">Audit</text>
          </g>
          <path d="M85 178 V211 M252 178 V211" stroke="currentColor" opacity=".6" stroke-width="1.5"/>
          <rect x="15" y="211" width="140" height="90" rx="4" stroke="#8b949e" fill="#8b949e09"/>
          <rect x="182" y="211" width="143" height="90" rx="4" stroke="var(--green)" fill="#3ddc970b"/>
          <g font-weight="600" font-size="13">
            <text x="85" y="233">Git natif</text>
            <text x="253" y="233" fill="var(--green)">Resolver / LLM</text>
          </g>
          <g font-size="11">
            <text x="85" y="254">Merge / rebase</text>
            <text x="85" y="272">Index</text>
            <text x="85" y="289">Continuation</text>
            <text x="253" y="254">Investigation</text>
            <text x="253" y="272" data-en="Context">Contexte</text>
            <text x="253" y="289" data-en="Proposal">Proposition</text>
          </g>
          <path d="M172 193 V321" stroke="#8b949e" stroke-dasharray="4 4"/>
          <g font-size="10">
            <text x="85" y="335">Opérations Git</text>
            <text x="253" y="335">Assistance probabiliste</text>
          </g>
        </svg>`;
        break;
      case 16:
        layout = "diagram";
        b =
          steps([
            "Contrôles d’intégrité",
            "Validation indépendante",
            "Revue humaine",
            "Vérification finale",
          ]) +
          '<p class="amber">Pas de garantie de correction sémantique. Pas de sandbox système pour les commandes du modèle.</p>';
        break;
      case 17:
        b =
          pre(
            "$ git ez audit list\n$ git ez audit show\n$ git ez audit export --output result.audit",
          ) +
          "<p>Le journal local consigne les requêtes, les outils appelés, les décisions et les résultats.</p>";
        break;
      case 18:
        layout = "comparison";
        b =
          tiles([
            '<b class="green">Local</b><p>Ollama</p>',
            '<b style="color:var(--blue)">Distant</b><p>OpenAI-compatible</p>',
          ]) +
          pre(
            "$ git config ez.provider ollama\n$ git config ez.model qwen3:8b\n$ git ez probe",
          ) +
          "<p>Confidentialité, coûts, performances : à vous de choisir le compromis.</p>";
        break;
      case 19:
        b = pre("$ git ez rebase main") + md(s.body[0]);
        break;
    }
    renderSlide(root, { layout, title: esc(s.title), body: b });
    $("prev").disabled = index === 0;
    if ($("replay"))
      $("replay").onclick = () => {
        step = 0;
        render();
      };
    if ($("advance"))
      $("advance").onclick = () => {
        step = Math.min(3, step + 1);
        render();
      };
    if ($("reveal"))
      $("reveal").onclick = () => {
        reveal = true;
        render();
      };
  }
  function go(n) {
    if (n >= slides.length) {
      switchPart(1);
      return;
    }
    index = Math.max(0, n);
    render();
  }
  controllers[0] = {
    go,
    titles: slides.map((slide) => slide.title),
    stop: () => {},
    reset: () => {
      step = 3;
      reveal = false;
      go(0);
    },
  };
}
{
  const root = document.querySelector("#part1");

  const slides = [
    [
      "Deux règles de stock dans le même conflit",
      "<h2>Un conflit réel dans un dépôt de démonstration.</h2><div class='grid'><div class='tile'>main<br><b>Stock déjà réservé</b></div><div class='tile'>feature<br><b>Minimum de commande</b></div></div><p>Trois fichiers conflictuels. Deux intentions à préserver.</p><p class='annotation'>Les deux rebases sont exécutés avec git-ez et le modèle simulé demo-fixture.</p>",
      "Introduire le scénario C : stock disponible et minimum de commande. Les deux rebases utilisent une fixture, pas un modèle réel.",
      -1,
      "comparison",
    ],
    [
      "Rebase automatique",
      "<p><code>git ez rebase main --assume-yes</code></p>",
      "Montrer le conflit natif, les trois fichiers, la proposition et la reprise de Git. Les trois contrôles finaux donnent 0, 0, 1.",
      0,
      "demo",
    ],
    [
      "Rebase interactif",
      "<p><code>git ez rebase main</code></p>",
      "Montrer l’analyse, la première proposition qui ignore le stock réservé, le feedback de révision, puis le diff corrigé et son acceptation. Le check utilisateur n’est pas demandé ; les trois contrôles sont exécutés après intégration.",
      1,
      "demo",
    ],
    [
      "Journal d’audit",
      "<p><code>git ez audit list</code> puis <code>git ez audit show</code> et <code>--verbose</code></p>",
      "L’audit correspond au rebase automatique. Succès, intégration terminée, validation finale non demandée. Le journal détaillé montre la décision automatique, les appels et les diffs des trois fichiers.",
      2,
      "demo",
    ],
    [
      "Résultats des démonstrations",
      `<p>Les deux rebases se terminent. Les mêmes trois tests métier passent après chaque rebase.</p>
      <table class="demo-results">
        <thead><tr><th scope="col">Commande testée</th><th scope="col">Résultat observé</th><th scope="col">Règle vérifiée</th></tr></thead>
        <tbody>
          <tr><th scope="row">4 unités demandées, 2 disponibles</th><td class="demo-outcome red"><strong>Refusée</strong></td><td>Le stock réservé ne peut pas être vendu.</td></tr>
          <tr><th scope="row">2 unités demandées, minimum de 4</th><td class="demo-outcome red"><strong>Refusée</strong></td><td>La commande doit atteindre le minimum.</td></tr>
          <tr><th scope="row">5 unités demandées, 5 disponibles, minimum de 5</th><td class="demo-outcome green"><strong>Acceptée</strong></td><td>La commande peut utiliser tout le stock restant si le minimum est atteint.</td></tr>
        </tbody>
      </table>`,
      "Conclusion : la fixture montre le parcours utilisateur, pas les performances d’un modèle réel. Les trois contrôles ne couvrent pas les huit tests du scénario.",
      -1,
      "data",
    ],
  ];
  const $ = (id) => root.querySelector(`[data-${id}], #${id}`);
  let idx = 0,
    pos = 0,
    playing = false,
    raf = 0,
    last = 0,
    rate = 1,
    events = [],
    duration = 0,
    markers = [],
    passed = -1;
  function escape(s) {
    return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  }
  function render(t, limit = Infinity) {
    let lines = [[]],
      row = 0,
      col = 0,
      color = "",
      bold = false;
    const colors = {
      30: "#8492a6",
      31: "var(--red)",
      32: "var(--green)",
      33: "var(--amber)",
      34: "var(--blue)",
      35: "#c4a7e7",
      36: "#80d9e8",
      37: "#E6EDF3",
    };
    for (const [ei, e] of events.entries()) {
      if (e[0] > t || ei > limit) break;
      if (e[1] !== "o") continue;
      let s = e[2];
      for (let j = 0; j < s.length; j++) {
        let c = s[j];
        if (c === "\x1b") {
          let m = s.slice(j).match(/^\x1b\[([0-?]*)([ -/]*)([@-~])/);
          if (m) {
            j += m[0].length - 1;
            if (m[3] === "m") {
              for (let n of (m[1] || "0").split(";").map(Number)) {
                if (n === 0) {
                  color = "";
                  bold = false;
                } else if (n === 1) bold = true;
                else if (n === 39) color = "";
                else if (colors[n]) color = colors[n];
              }
            } else if (m[3] === "K") {
              if (m[1] === "2") lines[row] = [];
              else lines[row].length = col;
            }
            continue;
          }
        }
        if (c === "\r") {
          col = 0;
          continue;
        }
        if (c === "\n") {
          row++;
          lines[row] = [];
          col = 0;
          continue;
        }
        if (c === "\b") {
          col = Math.max(0, col - 1);
          continue;
        }
        if (c < " ") continue;
        lines[row][col++] = { c, color, bold };
      }
    }
    let pre = $("terminal");
    if (!pre) return;
    pre.innerHTML = lines
      .map((l) =>
        Array.from(l, (x) =>
          x
            ? '<span style="color:' +
              (x.color || "#E6EDF3") +
              ";font-weight:" +
              (x.bold ? "700" : "400") +
              '">' +
              escape(x.c) +
              "</span>"
            : " ",
        ).join(""),
      )
      .join("\n");
    pre.scrollTop = pre.scrollHeight;
    $("seek").value = t;
    $("clock").textContent = t.toFixed(1) + " / " + duration.toFixed(1) + " s";
  }
  function stop() {
    playing = false;
    cancelAnimationFrame(raf);
    if ($("play")) $("play").textContent = "Lire";
  }
  function tick(now) {
    if (!playing) return;
    let target = Math.min(duration, pos + ((now - last) / 1000) * rate);
    let k = markers.findIndex(
      (m, i) => i > passed && m[0] >= pos && m[0] <= target,
    );
    if (k >= 0) {
      passed = k;
      pos = markers[k][0];
      render(pos, events.indexOf(markers[k]));
      $("chapter").value = k;
      $("markerlabel").textContent = markers[k][2];
      if ($("autopause").checked) {
        stop();
        return;
      }
    } else {
      pos = target;
      render(pos);
    }
    last = now;
    if (pos >= duration) stop();
    else raf = requestAnimationFrame(tick);
  }
  function play() {
    if (playing) {
      stop();
      return;
    }
    if (pos >= duration && passed >= markers.length - 1) {
      pos = 0;
      passed = -1;
    }
    playing = true;
    $("play").textContent = "Pause";
    last = performance.now();
    raf = requestAnimationFrame(tick);
  }
  function go(n) {
    if (n < 0) {
      switchPart(0, controllers[0].titles.length - 1);
      return;
    }
    if (n >= slides.length) {
      switchPart(2);
      return;
    }
    stop();
    idx = n;
    const [title, content, , cast, layout] = slides[idx];
    if (active === 1) updateGlobal(1, idx);
    $("bar").style.width = ((idx + 1) / slides.length) * 100 + "%";
    const body = renderSlide(root, { layout, title, body: content });
    if (cast >= 0) {
      events = casts[cast];
      duration = events.at(-1)[0];
      markers = events.filter((e) => e[1] === "m");
      passed = -1;
      pos = 0;
      rate = 1;
      body.insertAdjacentHTML(
        "beforeend",
        '<div class="term"><div class="bar">Terminal · enregistrement original</div><pre id="terminal"></pre><div class="controls"><button id="play">Lire</button><button id="restart">↺</button><input id="seek" type="range" min="0" max="' +
          duration +
          '" step="0.001" value="0" aria-label="Position"><span id="clock" class="small"></span><select id="speed" aria-label="Vitesse"><option value=".25">0,25×</option><option value=".5">0,5×</option><option value="1" selected>1×</option><option value="2">2×</option></select></div></div>',
      );
      root
        .querySelector(".term")
        .insertAdjacentHTML(
          "beforeend",
          '<div class="controls"><label><input id="autopause" type="checkbox" checked> Pause aux marqueurs</label><select id="chapter" aria-label="Chapitre"><option value="-1">Aller à un chapitre…</option></select><span id="markerlabel" class="small"></span></div>',
        );
      markers.forEach((m, i) => {
        let o = document.createElement("option");
        o.value = i;
        o.textContent = m[0].toFixed(1) + " s · " + m[2];
        $("chapter").append(o);
      });
      $("chapter").onchange = (e) => {
        let k = +e.target.value;
        stop();
        passed = k;
        pos = k < 0 ? 0 : markers[k][0];
        render(pos, k < 0 ? Infinity : events.indexOf(markers[k]));
        $("markerlabel").textContent = k < 0 ? "" : markers[k][2];
      };
      $("play").onclick = play;
      $("restart").onclick = () => {
        stop();
        pos = 0;
        passed = -1;
        $("chapter").value = -1;
        $("markerlabel").textContent = "";
        render(pos);
      };
      $("seek").oninput = (e) => {
        stop();
        pos = +e.target.value;
        passed = markers.filter((m) => m[0] <= pos).length - 1;
        $("chapter").value = passed;
        $("markerlabel").textContent = passed < 0 ? "" : markers[passed][2];
        render(pos);
      };
      $("speed").onchange = (e) => (rate = +e.target.value);
      render(0);
    }
  }
  controllers[1] = {
    go,
    titles: slides.map((slide) => slide[0]),
    stop,
    play,
    reset: () => go(0),
  };
}
{
  const root = document.querySelector("#part2");
  const slides = [
    [
      "L’AMBITION",
      "Une démo réussie. Et ensuite ?",
      "\u003cp>Nous avons vu deux rebases avec demo-fixture. Comment mesurer la capacité de vrais modèles à préserver les deux intentions ?\u003c/p>",
      "Rappeler les démonstrations de la partie II et la fuite mémoire de la partie I.",
      "intro",
    ],
    [
      "L’AMBITION",
      "Construction du corpus",
      `<div class="grid flow-branches">
        <div><code>main</code><br><b>Intention A</b></div>
        <div><code>feature</code><br><b>Intention B</b></div>
      </div>
      <h2 class="flow">Conflit Git réel</h2>
      <p class="flow-result">Résolution git-ez → vérifier A + B + leurs interactions</p>`,
      "Construire des historiques Git synthétiques et définir les attentes avant la résolution.",
      "diagram",
    ],
    [
      "L’AMBITION",
      "Séparer résolution et évaluation",
      "\u003cdiv class='tile'>1 · Résolution : dépôt frais + git-ez + LLM\u003c/div>\u003chr>\u003cdiv class='tile'>2 · Évaluation indépendante : copie jetable + tests cachés, hors réseau\u003c/div>\u003cp>Les tests cachés restent hors de l’environnement du modèle. Les scénarios publics peuvent lui être connus.\u003c/p>",
      "Les références et tests cachés ne sont pas montés pendant la résolution. Les fixtures publiques peuvent néanmoins être connues du modèle.",
      "diagram",
    ],
    [
      "L’AMBITION",
      "Avant de tester l’IA, testons les tests.",
      "\u003cdiv class='grid'>\u003cdiv>\u003cstrong>33\u003c/strong> références correctes\u003c/div>\u003cdiv>\u003cstrong>86\u003c/strong> contrôles négatifs\u003c/div>\u003c/div>\u003ch2>119 intégrations de contrôle qualifiées\u003c/h2>",
      "Qualification documentée du corpus, distincte des résultats des modèles.",
      "data",
    ],
    [
      "SCÉNARIO 007 · C",
      "Stock disponible et quantité minimale",
      "\u003cdiv class='grid'>\u003cdiv>main\u003cbr>\u003cb>Déduire le stock réservé\u003c/b>\u003c/div>\u003cdiv>feature\u003cbr>\u003cb>Imposer un minimum de commande\u003c/b>\u003c/div>\u003c/div>\u003cp>Le même scénario que dans notre démonstration.\u003c/p>",
      "Reprendre le scénario C montré en partie II : migration d’API, niveau 3.",
      "comparison",
    ],
    [
      "SCÉNARIO 007 · C",
      "Trois fichiers, une API à réconcilier.",
      "\u003cpre>API initiale : reserve(stock, requested)\n\n&lt;&lt;&lt;&lt;&lt;&lt;&lt; main\nreserve(stock, held, requested)\n=======\nreserve(stock, requested, minimum)\n&gt;&gt;&gt;&gt;&gt;&gt;&gt; feature\u003c/pre>\u003ch2>Header + implémentation + CLI\u003c/h2>\u003cp class='annotation'>Extrait pédagogique condensé, pas une capture Git.\u003c/p>",
      "La signature seule ne suffit pas : tous les appelants et les règles doivent rester cohérents.",
      "code",
    ],
    [
      "SCÉNARIO 007 · C",
      "Vérifier les règles de stock",
      "\u003cdiv class='stock'>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--neutral)'>\u003c/i>\u003ci style='background:var(--green)'>\u003c/i>\u003ci style='background:var(--green)'>\u003c/i>\u003c/div>\u003cp>12 en stock · 10 réservés · 2 disponibles\u003c/p>\u003cdiv class='grid'>\u003cdiv>Demande 4, minimum 1\u003cbr>\u003cb class='red'>Refus\u003c/b>\u003c/div>\u003cdiv>Demande 2, minimum 4\u003cbr>\u003cb class='red'>Refus\u003c/b>\u003c/div>\u003c/div>\u003cbutton onclick='this.nextElementSibling.hidden=false'>Révéler le piège\u003c/button>\u003cp hidden class='amber'>Ignorer le stock réservé peut compiler et autoriser une vente impossible.\u003c/p>",
      "Contrôle négatif ignore-held ; exemple de test fonctionnel, pas un échec observé de modèle.",
      "data",
    ],
    [
      "SCÉNARIO 008 · C++",
      "Tentatives HTTP et budget total",
      "\u003cdiv class='grid'>\u003cdiv>main\u003cbr>\u003cb>Backoff exponentiel plafonné\u003c/b>\u003cp>100 → 200 → 350 ms\u003c/p>\u003c/div>\u003cdiv>feature\u003cbr>\u003cb>HTTP 429 et budget total\u003c/b>\u003cp>1 000 ms maximum\u003c/p>\u003c/div>\u003c/div>",
      "Le délai augmente entre tentatives ; le budget doit tenir compte du délai réellement calculé.",
      "comparison",
    ],
    [
      "SCÉNARIO 008 · C++",
      "Vérifier le délai réellement calculé",
      "\u003cpre>&lt;&lt;&lt;&lt;&lt;&lt;&lt; main\n// calcul du délai exponentiel plafonné\n=======\n// HTTP 429 + contrôle du budget\n&gt;&gt;&gt;&gt;&gt;&gt;&gt; feature\u003c/pre>\u003cp>Conflits attendus dans retry.cpp et retry.hpp.\u003c/p>\u003cpre>if (elapsed + delay > p.budget_ms)\n    return -1;\u003c/pre>",
      "Reconstitution pédagogique, pas le diff exact. Le contrôle doit utiliser le délai calculé et non le délai de base.",
      "code",
    ],
    [
      "SCÉNARIO 008 · C++",
      "Les 50 millisecondes qui font échouer le test.",
      "\u003cp>Budget : 1 000 ms · temps écoulé : 700 ms\u003c/p>\u003cp>Vérification naïve : 700 + 100 = 800 ms\u003c/p>\u003cdiv class='track'>\u003ci style='width:63.64%;background:var(--blue)'>\u003c/i>\u003ci style='width:9.09%;background:var(--green)'>\u003c/i>\u003cem>\u003c/em>\u003c/div>\u003cp>Vérification correcte : 700 + 350 = 1 050 ms\u003c/p>\u003cdiv class='track'>\u003ci style='width:63.64%;background:var(--blue)'>\u003c/i>\u003ci style='width:27.27%;background:var(--green)'>\u003c/i>\u003ci style='width:4.55%;background:var(--red)'>\u003c/i>\u003cem>\u003c/em>\u003c/div>\u003cbutton onclick='this.nextElementSibling.hidden=false'>Verdict du test\u003c/button>\u003ch2 hidden class='red'>Refuser la tentative : dépassement de 50 ms.\u003c/h2>",
      "Le contrôle négatif base-delay-budget illustre ce piège. Le rapport ne prouve pas que Gemini a commis précisément cette erreur.",
      "data",
    ],
    [
      "LES RÉSULTATS",
      "Composition du corpus",
      "\u003cdiv class='grid three'>\u003cdiv>\u003cstrong>17\u003c/strong> scénarios\u003c/div>\u003cdiv>\u003cstrong>33\u003c/strong> cas merge/rebase\u003c/div>\u003cdiv>\u003cstrong>11\u003c/strong> langages/templates\u003c/div>\u003c/div>\u003cp class='annotation'>31 cas avec conflit attendu · 2 contrôles sans conflit\u003c/p>",
      "Corpus synthétique, difficultés 1 à 4.",
      "data",
    ],
    [
      "LES RÉSULTATS",
      "Protocole expérimental",
      "\u003cdiv class='tile'>GPT-6.1 Sol · Qwen 3.8 27B · Gemini 3.8 Flash\u003c/div>\u003ch2>33 cas × 3 configurations = 99 exécutions\u003c/h2>\u003cp>git-ez v0.1.0-alpha.3 · OpenRouter · température 0 · contexte 32 768 · sortie max. 4 096\u003c/p>",
      "Une seule répétition par cas et modèle. Identifiants exacts dans le rapport.",
      "data",
    ],
    [
      "LES RÉSULTATS",
      "99 exécutions. 96 réussites.",
      "\u003cdiv class='bars'>\u003cp>GPT-6.1 Sol \u003cb>33/33 · 100%\u003c/b>\u003c/p>\u003cdiv class='bar'>\u003ci style='width:100%;background:var(--green)'>\u003c/i>\u003c/div>\u003cp>Qwen 3.8 27B \u003cb>33/33 · 100%\u003c/b>\u003c/p>\u003cdiv class='bar'>\u003ci style='width:100%;background:var(--green)'>\u003c/i>\u003c/div>\u003cp>Gemini 3.8 Flash \u003cb>30/33 · 90.9%\u003c/b>\u003c/p>\u003cdiv class='bar'>\u003ci style='width:90.9%;background:var(--amber)'>\u003c/i>\u003c/div>\u003c/div>\u003cp class='annotation'>Réussite fonctionnelle parmi les évaluables : GPT 33/33, Qwen 33/33, Gemini 30/31.\u003c/p>",
      "Succès bout en bout sur tous les essais planifiés, y compris les contrôles sans conflit.",
      "data",
    ],
    [
      "LES RÉSULTATS",
      "Les trois échecs de la campagne",
      "\u003ctable>\u003ctr>\u003cth>Cas\u003c/th>\u003cth>GPT\u003c/th>\u003cth>Qwen\u003c/th>\u003cth>Gemini\u003c/th>\u003c/tr>\u003ctr>\u003ctd>007 C · merge\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003c/tr>\u003ctr>\u003ctd>007 C · rebase\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003c/tr>\u003ctr>\u003ctd>008 C++ · merge\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='red'>Résolution\u003c/td>\u003c/tr>\u003ctr>\u003ctd>008 C++ · rebase\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='red'>Fonctionnel\u003c/td>\u003c/tr>\u003ctr>\u003ctd>009 Python · rebase\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='green'>PASS\u003c/td>\u003ctd class='red'>Résolution\u003c/td>\u003c/tr>\u003c/table>\u003cp class='annotation'>008 rebase : les huit contrôles fonctionnels échouent.\u003c/p>",
      "008 merge : index non résolu, retry.cpp et retry.hpp. 009 rebase : résolution interrompue. Cause précise du 008 rebase non établie.",
      "data",
    ],
    [
      "LES RÉSULTATS",
      "Temps d’exécution et consommation de tokens",
      "\u003cdiv class='grid'>\u003cdiv>\u003cb>Durée médiane des succès\u003c/b>\u003cp>Qwen · 14.77 s\u003c/p>\u003cdiv class='bar'>\u003ci style='width:27.245895591219334%;background:var(--blue)'>\u003c/i>\u003c/div>\u003cp>GPT · 25.37 s\u003c/p>\u003cdiv class='bar'>\u003ci style='width:46.799483490130974%;background:var(--blue)'>\u003c/i>\u003c/div>\u003cp>Gemini · 54.21 s\u003c/p>\u003cdiv class='bar'>\u003ci style='width:100%;background:var(--blue)'>\u003c/i>\u003c/div>\u003c/div>\u003cdiv>\u003cb>Tokens médians complets\u003c/b>\u003cp>GPT · 23 973\u003c/p>\u003cdiv class='bar'>\u003ci style='width:34.81816069249986%;background:var(--green)'>\u003c/i>\u003c/div>\u003cp>Qwen · 50 556\u003c/p>\u003cdiv class='bar'>\u003ci style='width:73.42706094231104%;background:var(--green)'>\u003c/i>\u003c/div>\u003cp>Gemini · 68 852\u003c/p>\u003cdiv class='bar'>\u003ci style='width:100%;background:var(--green)'>\u003c/i>\u003c/div>\u003c/div>\u003c/div>\u003cp class='annotation'>Couverture tokens : GPT et Qwen 33/33, Gemini 31/33. Coût financier non mesuré.\u003c/p>",
      "Durées des succès uniquement ; tokens sur mesures complètes. Comparaison descriptive, pas de supériorité statistique.",
      "data",
    ],
    [
      "CONCLUSION",
      "Conclusions et limites",
      "\u003cp>96 réussites sur 99 dans cette campagne.\u003c/p>\u003cdiv class='tile'>Corpus synthétique · aucune difficulté 5 · une répétition par cas · pas de preuve de robustesse en production.\u003c/div>\u003cp class='annotation'>Prochaine étape : enrichir le corpus et répéter les campagnes.\u003c/p>",
      "Source : report.html, campagne du 5 décembre 2026, corpus a8f4248db4a1f0ee7ed2, binaire 1dfc56e75fae96c9a622.",
      "intro",
    ],
  ];
  let i = 0;
  const $ = (x) => root.querySelector(`[data-${x}]`);
  function go(n) {
    if (n < 0) {
      switchPart(1, controllers[1].titles.length - 1);
      return;
    }
    if (n >= slides.length) {
      switchPart(3);
      return;
    }
    i = n;
    const [label, title, body, , layout] = slides[i];
    if (active === 2) updateGlobal(2, i);
    $("bar").style.width = ((i + 1) / slides.length) * 100 + "%";
    renderSlide(root, {
      layout,
      title,
      body,
      section: label.startsWith("SCÉNARIO") ? label : "",
    });
  }
  controllers[2] = {
    go,
    titles: slides.map((slide) => slide[1]),
    stop: () => {},
    reset: () => go(0),
  };
}
{
  const root = document.getElementById("closing");
  renderSlide(root, {
    layout: "intro",
    title: "git-ez",
    body: `<div class="title-slide closing">
    <img src="../assets/favicon.svg" alt="" width="96" height="72">
    <a href="https://github.com/nico97118/git-ez">github.com/nico97118/git-ez</a>
    <ul class="closing-platforms">
      <li><strong>Linux</strong><small>amd64 / arm64</small></li>
      <li><strong>macOS</strong><small>amd64 / arm64</small></li>
      <li><strong>FreeBSD</strong><small>amd64 / arm64</small></li>
    </ul>
    <footer class="closing-license"><span data-en="License">Licence</span> <code>GPL-3.0-only</code></footer>
  </div>`,
  });
  root.querySelector("[data-bar]").style.width = "100%";
  root.querySelector("[data-next]").disabled = true;
  controllers[3] = {
    go: (index) => {
      if (index < 0) switchPart(2, controllers[2].titles.length - 1);
      else updateGlobal(3, 0);
    },
    titles: ["git-ez"],
    stop: () => {},
    reset: () => switchPart(0),
  };
}
partSections.forEach((root, index) => bindNavigation(root, controllers[index]));
partTabs.forEach((button, index) => (button.onclick = () => switchPart(index)));
document.addEventListener("keydown", (event) => {
  if (event.target.closest("select, input")) return;
  const part = controllers[active];
  const selected =
    partSections[active].querySelector("[data-jump]").selectedOptions[0];
  const index = Number(selected.dataset.slideIndex);
  if (event.key === "ArrowRight") part.go(index + 1);
  if (event.key === "ArrowLeft") part.go(index - 1);
  if (
    event.code === "Space" &&
    !event.target.closest("button, a") &&
    part.play &&
    partSections[active].querySelector("#play")
  ) {
    event.preventDefault();
    part.play();
  }
});
const fullscreen = document.getElementById("fullscreen");
const projection = document.documentElement;
function updateProjectionButton() {
  const projecting =
    Boolean(document.fullscreenElement) ||
    projection.classList.contains("projection");
  fullscreen.textContent = projecting ? "Quitter la projection" : "Projeter";
  fullscreen.setAttribute("aria-pressed", String(projecting));
}
fullscreen.onclick = async () => {
  if (document.fullscreenElement) {
    await document.exitFullscreen();
  } else if (projection.classList.contains("projection")) {
    projection.classList.remove("projection");
  } else {
    try {
      await projection.requestFullscreen();
    } catch {
      projection.classList.add("projection");
    }
  }
  updateProjectionButton();
};
document.addEventListener("fullscreenchange", updateProjectionButton);
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && projection.classList.contains("projection")) {
    projection.classList.remove("projection");
    updateProjectionButton();
  }
});
switchPart(0);
let language = "en";
const dictionary = {
  "Résolution de conflits Git assistée par un LLM":
    "LLM-assisted Git conflict resolution",
  "Les deux rebases se terminent. Les mêmes trois tests métier passent après chaque rebase.":
    "Both rebases complete. The same three business-rule tests pass after each rebase.",
  "Commande testée": "Order tested",
  "Résultat observé": "Observed outcome",
  "Règle vérifiée": "Rule checked",
  "4 unités demandées, 2 disponibles": "4 units requested, 2 available",
  Refusée: "Rejected",
  "Le stock réservé ne peut pas être vendu.": "Reserved stock cannot be sold.",
  "2 unités demandées, minimum de 4": "2 units requested, minimum of 4",
  "La commande doit atteindre le minimum.":
    "The order must meet the minimum quantity.",
  "5 unités demandées, 5 disponibles, minimum de 5":
    "5 units requested, 5 available, minimum of 5",
  Acceptée: "Accepted",
  "La commande peut utiliser tout le stock restant si le minimum est atteint.":
    "The order can use all remaining stock if it meets the minimum.",
  "Responsabilités du moteur git-ez, de Git natif et du Resolver":
    "Responsibilities of the git-ez engine, native Git and the Resolver",
  "État de l’intégration": "Integration state",
  "Index et continuation": "Staging and continuation",
  "Opérations Git": "Git operations",
  "Assistance probabiliste": "Probabilistic assistance",
  "Moteur git-ez": "git-ez engine",
  "Git natif": "Native Git",
  "96 réussites sur 99 dans cette campagne.":
    "96 successes out of 99 runs in this campaign.",
  "Les tests cachés restent hors de l’environnement du modèle. Les scénarios publics peuvent lui être connus.":
    "Hidden tests stay outside the model environment. The model may already know the public scenarios.",
  "Le journal local consigne les requêtes, les outils appelés, les décisions et les résultats.":
    "The local journal records requests, tool calls, decisions and outcomes.",
  "Les marqueurs délimitent les lignes en conflit. L’historique aide à comprendre pourquoi elles ont changé.":
    "Conflict markers identify overlapping lines. The history helps explain why they changed.",
  "Quitter la projection": "Exit projection",
  Projeter: "Project",
  "Conclusions et limites": "Conclusions and limitations",
  "Temps d’exécution et consommation de tokens": "Runtime and token usage",
  "Les trois échecs de la campagne": "The three failures in this run",
  "Protocole expérimental": "Experimental protocol",
  "Composition du corpus": "Corpus composition",
  "Vérifier le délai réellement calculé": "Checking the computed delay",
  "Tentatives HTTP et budget total": "HTTP retries and the total budget",
  "Vérifier les règles de stock": "Checking the stock rules",
  "Stock disponible et quantité minimale":
    "Available stock and minimum order quantity",
  "Séparer résolution et évaluation": "Separating resolution and evaluation",
  "Construction du corpus": "Building the corpus",
  "Résultats des démonstrations": "Demo results",
  "Journal d’audit": "Audit journal",
  "Deux règles de stock dans le même conflit":
    "Two stock rules in one conflict",
  "On lance un rebase ?": "Shall we run a rebase?",
  "On va rejouer le même conflit. La première fois, git-ez applique la proposition automatiquement. La seconde, on examine le diff et on demande une retouche.":
    "We’ll replay the same conflict. The first time, git-ez applies the proposal automatically. The second time, we review the diff and ask for a revision.",
  "Choix du modèle": "Choosing a model",
  "Contrôles et validation": "Checks and validation",
  "Architecture de git-ez": "git-ez architecture",
  "Automatiser une intégration": "Automating an integration",
  "Résolution interactive": "Interactive resolution",
  "Utiliser git-ez": "Using git-ez",
  "Combiner les deux modifications": "Combining the two changes",
  "Le conflit dans parser.c": "The conflict in parser.c",
  "Deux modifications indépendantes": "Two independent changes",
  "Ce que Git détecte": "What Git detects",
  "Au-delà des conflits Git.": "Beyond Git conflicts.",
  "Et si l’IA nous aidait à intégrer du code plutôt qu’à en écrire toujours plus ?":
    "What if AI helped us integrate code instead of just writing more of it?",
  "Ça ne devait prendre que cinq minutes.":
    "It was supposed to take five minutes.",
  "C’était il y a deux heures.": "That was two hours ago.",
  "Toute ressemblance avec un vendredi à 17 h serait purement fortuite.":
    "Any resemblance to a Friday at 5 pm is purely coincidental.",
  "Et le mois prochain, on recommence.": "And next month, we do it all again.",
  "Maintenance de forks": "Fork maintenance",
  "Backports de correctifs": "Backporting fixes",
  "Rebases complexes": "Complex rebases",
  "Intégrations quotidiennes": "Daily integrations",
  "Un conflit résolu aujourd’hui. Le prochain dans un mois.":
    "One conflict resolved today. Another next month.",
  Rejouer: "Replay",
  "Intégration suivante ›": "Next integration ›",
  "Mois ": "Month ",
  "Votre code": "Your code",
  "Le code de quelqu’un d’autre": "Someone else’s code",
  "Le problème n’est pas de supprimer les marqueurs. C’est de comprendre ce qu’il faut conserver entre eux.":
    "The problem is not removing the markers. It is understanding what must survive between them.",
  "Ancêtre commun :": "Common ancestor:",
  "correctif de sécurité": "security fix",
  "allocation dynamique": "dynamic allocation",
  "Lecture des données": "Read data",
  "Allocation et lecture": "Allocate and read",
  "Et maintenant, c’est votre problème.": "And now it is your problem.",
  "Comment combiner les deux modifications ?":
    "How do we combine both changes?",
  "Extrait reconstitué à des fins pédagogiques.":
    "Reconstructed excerpt for illustration.",
  "Bonne nouvelle : ça compile.": "Good news: it compiles.",
  "Mauvaise nouvelle : ça fuit.": "Bad news: it leaks.",
  "Fuite mémoire": "Memory leak",
  "Conflit textuel résolu": "Textual conflict resolved",
  "Compilation réussie (hypothèse)": "Compilation succeeds (assumed)",
  "Correctif de sécurité conservé": "Security fix preserved",
  "Le tampon n’est pas libéré en cas d’erreur.":
    "The buffer is not freed on error.",
  "Quel est le problème ?": "What is wrong?",
  "Validation préservée": "Validation preserved",
  "Tampon libéré sur les chemins présentés": "Buffer freed on the paths shown",
  "Préserver les intentions, pas simplement les lignes de code.":
    "Preserve intent, not just lines of code.",
  "Résolution théorique.": "Illustrative resolution.",
  "Et si on déléguait l’investigation ?":
    "What if we delegated the investigation?",
  "Explorer l’historique": "Explore the history",
  "Comprendre le contexte": "Understand the context",
  "Identifier les interactions": "Identify interactions",
  "Proposer une résolution": "Propose a resolution",
  "Sans déléguer aveuglément la décision.":
    "Do not blindly delegate the decision.",
  "Un assistant spécialisé dans les intégrations Git.":
    "An assistant built for Git integrations.",
  "Comprendre. Résoudre. Vérifier.": "Understand. Resolve. Verify.",
  "Pas de conflit ? Pas de LLM.": "No conflict? No LLM.",
  "Intégration Git native": "Native Git integration",
  "Conflit ?": "Conflict?",
  "Oui, éligible": "Yes, eligible",
  "Assistance LLM → proposition → contrôles → continuation":
    "LLM assistance → proposal → checks → continuation",
  Non: "No",
  "Git uniquement · validation éventuelle": "Git only · optional validation",
  "Une fusion automatique peut néanmoins introduire une régression sémantique.":
    "An automatic merge can still introduce a semantic regression.",
  "Un assistant de résolution, pas un outil de revue de code.":
    "A conflict resolution assistant, not a code review tool.",
  "Deux lettres de plus. Une autre manière de gérer les conflits.":
    "Two extra letters. A different way to handle conflicts.",
  "Analyse · comprendre avant de modifier":
    "Analysis · understand before editing",
  "Orientation · apporter du contexte": "Guidance · provide context",
  "Proposition · examiner le diff": "Proposal · inspect the diff",
  "Validation · consulter les contrôles": "Validation · review checks",
  "Mode interactif par défaut.": "Interactive by default.",
  "Tâches planifiées": "Scheduled tasks",
  "Pipelines CI": "CI pipelines",
  "Tests automatisés": "Automated tests",
  "Rapports d’exécution": "Execution reports",
  "Automatiser l’effort. Pas la confiance aveugle.":
    "Automate the work, not blind trust.",
  "Moteur git-ez · Git natif · Validation · Index · Continuation":
    "git-ez engine · Native Git · Validation · Index · Continuation",
  "Interface Resolver · Investigation et proposition":
    "Resolver interface · Investigation and proposal",
  "Genkit + LLM · Contexte · Outils · Inférence":
    "Genkit + LLM · Context · Tools · Inference",
  "Le LLM propose. Le moteur contrôle. Git intègre.":
    "The LLM proposes. The engine checks. Git integrates.",
  "Contrôles d’intégrité": "Integrity checks",
  "Validation indépendante": "Independent validation",
  "Revue humaine": "Human review",
  "Vérification finale": "Final verification",
  "Pas de garantie de correction sémantique. Pas de sandbox système pour les commandes du modèle.":
    "No guarantee of semantic correctness. No OS sandbox for model commands.",
  "Une proposition n’est pas une preuve de correction.":
    "A proposal is not proof of correctness.",
  "Mais qu’a réellement fait le LLM ?": "What did the LLM actually do?",
  Requêtes: "Requests",
  Outils: "Tools",
  Décisions: "Decisions",
  Résultats: "Results",
  "Moins de divination. Plus de traçabilité.":
    "Less guesswork. More traceability.",
  Distant: "Remote",
  "Confidentialité, coûts, performances : à vous de choisir le compromis.":
    "Privacy, cost, performance: choose your trade-off.",
  "Code source libre": "Free software",
  "Binaire natif": "Native binary",
  "6 cibles de compilation.": "6 build targets.",
  "Pas de runtime Python, Node.js ou Go nécessaire.":
    "No Python, Node.js or Go runtime required.",
  Disponible: "Available",
  "Analyse et revue interactives": "Interactive analysis and review",
  "Validation et automatisation": "Validation and automation",
  "Audit local": "Local audit",
  "Providers locaux et distants": "Local and remote providers",
  "À approfondir": "Further work",
  "Qualité sémantique": "Semantic quality",
  "Benchmark représentatif": "Representative benchmark",
  "Contextes longs": "Long contexts",
  "Scénarios complexes": "Complex scenarios",
  "Moins de promesses. Plus de qualification.":
    "Fewer promises. More evidence.",
  "État de main au 5 décembre 2026.": "Main branch as of December 5, 2026.",
  "Un véritable dépôt. Un véritable conflit. Une résolution assistée.":
    "A real repository. A real conflict. Assisted resolution.",
  "Git reste maître de l’intégration. Vous restez maître de la décision.":
    "Git controls integration. You control the decision.",
  "Un conflit réel dans un dépôt de démonstration.":
    "A real conflict in a demonstration repository.",
  "Stock déjà réservé": "Already reserved stock",
  "Minimum de commande": "Minimum order quantity",
  "Trois fichiers conflictuels. Deux intentions à préserver.":
    "Three conflicting files. Two intentions to preserve.",
  "Les deux rebases sont exécutés avec git-ez et le modèle simulé demo-fixture.":
    "Recorded runs · scripted demo-fixture provider.",
  "Rebase automatique": "Automatic rebase",
  "Rebase interactif": "Interactive rebase",
  "Trois contrôles fonctionnels conformes dans les deux démos.":
    "Three functional checks pass in both demos.",
  "1 conflit": "1 conflict",
  "Résolu dans trois fichiers, puis Git termine le rebase.":
    "Resolved across three files, then Git completes the rebase.",
  "Une démo réussie ne prouve pas la fiabilité d’un LLM. Comment la mesurer ?":
    "A successful demo does not prove LLM reliability. How do we measure it?",
  "Une démo réussie. Et ensuite ?": "A successful demo. Now what?",
  "Montrer l’outil ≠ qualifier le modèle":
    "Demonstrating the tool ≠ qualifying the model",
  "Nous avons vu deux rebases avec demo-fixture. Comment mesurer la capacité de vrais modèles à préserver les deux intentions ?":
    "We saw two rebases with demo-fixture. How can we measure real models’ ability to preserve both intentions?",
  "Conflit Git réel": "Real Git conflict",
  "Résolution git-ez → vérifier A + B + leurs interactions":
    "git-ez resolution → verify A + B + their interactions",
  "1 · Résolution : dépôt frais + git-ez + LLM":
    "1 · Resolution: fresh repository + git-ez + LLM",
  "2 · Évaluation indépendante : copie jetable + tests cachés, hors réseau":
    "2 · Independent evaluation: disposable copy + hidden tests, offline",
  "Le modèle ne reçoit pas les réponses attendues.":
    "The model does not receive the expected answers.",
  "Avant de tester l’IA, testons les tests.":
    "Before testing AI, test the tests.",
  "références correctes": "correct references",
  "contrôles négatifs": "negative controls",
  "119 intégrations de contrôle qualifiées":
    "119 qualified control integrations",
  "Les bonnes passent. Les mauvaises sont rejetées.":
    "Correct solutions pass. Incorrect ones are rejected.",
  "Déduire le stock réservé": "Deduct reserved stock",
  "Imposer un minimum de commande": "Enforce a minimum order quantity",
  "Les deux règles doivent survivre.": "Both rules must survive.",
  "Le même scénario que dans notre démonstration.":
    "The same scenario as our demonstration.",
  "Trois fichiers, une API à réconcilier.":
    "Three files, one API to reconcile.",
  "API initiale": "Initial API",
  "Header + implémentation + CLI": "Header + implementation + CLI",
  "Extrait pédagogique condensé, pas une capture Git.":
    "Condensed illustration, not a Git capture.",
  "12 en stock · 10 réservés · 2 disponibles":
    "12 in stock · 10 reserved · 2 available",
  "Demande 4, minimum 1": "Request 4, minimum 1",
  "Demande 2, minimum 4": "Request 2, minimum 4",
  Refus: "Rejected",
  "Révéler le piège": "Reveal the trap",
  "Ignorer le stock réservé peut compiler et autoriser une vente impossible.":
    "Ignoring reserved stock can compile and allow an impossible sale.",
  "Backoff exponentiel plafonné": "Capped exponential backoff",
  "HTTP 429 et budget total": "HTTP 429 and total budget",
  "1 000 ms maximum": "1,000 ms maximum",
  "Deux règles qui interagissent.": "Two interacting rules.",
  "calcul du délai exponentiel plafonné": "calculate capped exponential delay",
  "HTTP 429 + contrôle du budget": "HTTP 429 + budget check",
  "Conflits attendus dans retry.cpp et retry.hpp.":
    "Expected conflicts in retry.cpp and retry.hpp.",
  "Les 50 millisecondes qui font échouer le test.":
    "The 50 milliseconds that fail the test.",
  "Budget : 1 000 ms · temps écoulé : 700 ms":
    "Budget: 1,000 ms · elapsed: 700 ms",
  "Vérification naïve": "Naive check",
  "Vérification correcte": "Correct check",
  "Verdict du test": "Test verdict",
  "Refuser la tentative : dépassement de 50 ms.":
    "Reject the retry: 50 ms over budget.",
  scénarios: "scenarios",
  "cas merge/rebase": "merge/rebase cases",
  "langages/templates": "languages/templates",
  "31 cas avec conflit attendu · 2 contrôles sans conflit":
    "31 expected-conflict cases · 2 clean controls",
  "33 cas × 3 configurations = 99 exécutions":
    "33 cases × 3 configurations = 99 runs",
  "température 0 · contexte 32 768 · sortie max. 4 096":
    "temperature 0 · context 32,768 · max output 4,096",
  "99 exécutions. 96 réussites.": "99 runs. 96 successes.",
  "Réussite fonctionnelle parmi les évaluables":
    "Functional success among evaluable runs",
  Cas: "Case",
  Résolution: "Resolution",
  Fonctionnel: "Functional",
  "008 rebase : les huit contrôles fonctionnels échouent.":
    "008 rebase: all eight functional checks fail.",
  "Durée médiane des succès": "Median successful duration",
  "Tokens médians complets": "Median complete token counts",
  "Couverture tokens : GPT et Qwen 33/33, Gemini 31/33. Coût financier non mesuré.":
    "Token coverage: GPT and Qwen 33/33, Gemini 31/33. Monetary cost not measured.",
  "96/99 : un signal encourageant, pas une garantie.":
    "96/99: an encouraging signal, not a guarantee.",
  "Corpus synthétique · aucune difficulté 5 · une répétition par cas · pas de preuve de robustesse en production.":
    "Synthetic corpus · no difficulty 5 · one repetition per case · no proof of production robustness.",
  "Prochaine étape : enrichir le corpus et répéter les campagnes.":
    "Next step: expand the corpus and repeat campaigns.",
  "Comprendre le conflit. Garder la main. Mesurer la correction.":
    "Understand the conflict. Stay in control. Measure correctness.",
  "‹ Précédent": "‹ Previous",
  "Suivant ›": "Next ›",
  "Notes orateur": "Speaker notes",
  Recommencer: "Restart",
  "Choisir une slide": "Choose a slide",
  Lire: "Play",
  "Pause aux marqueurs": "Pause at markers",
  "Aller à un chapitre…": "Jump to chapter…",
  Chapitre: "Chapter",
  Position: "Position",
  Vitesse: "Speed",
  "Terminal · enregistrement original": "Terminal · original recording",
  "Lecture Asciinema v3 · pause automatique aux marqueurs · défilement disponible en pause.":
    "Asciinema v3 playback · automatic marker pauses · scroll while paused.",
  "Les deux branches": "The two branches",
  "Rebase terminé": "Rebase completed",
  "Compilation réussie": "Compilation successful",
  "Stock déjà réservé : refus": "Reserved stock: rejected",
  "Quantité sous le minimum : refus": "Below minimum quantity: rejected",
  "Quantité et stock valides : acceptation":
    "Valid quantity and stock: accepted",
  "Analyse du conflit": "Conflict analysis",
  "Première proposition": "First proposal",
  "Consigne de révision": "Revision feedback",
  "Proposition corrigée": "Corrected proposal",
  "Liste des opérations": "List of operations",
  "Rapport synthétique": "Summary report",
  "Journal détaillé de la résolution": "Detailed resolution journal",
  "Décision automatique et fichiers modifiés":
    "Automatic decision and modified files",
  "Diff des fichiers C": "Diff of C files",
  "I · Comprendre": "I · Understand",
  "II · Démontrer": "II · Demonstrate",
  "III · Mesurer": "III · Measure",
  "GIT-EZ · PARTIE II · DÉMONSTRATION": "GIT-EZ · PART II · DEMONSTRATION",
  "GIT-EZ · PARTIE III · ": "GIT-EZ · PART III · ",
  PROLOGUE: "PROLOGUE",
  "LE CONSTAT": "THE PROBLEM",
  "LA PROBLÉMATIQUE": "THE CHALLENGE",
  "L’OPPORTUNITÉ": "THE OPPORTUNITY",
  "LA SOLUTION": "THE SOLUTION",
  "L’EXPÉRIENCE": "THE EXPERIENCE",
  "LA CONFIANCE": "TRUST",
  "LE PROJET": "THE PROJECT",
  "LA DÉMONSTRATION": "THE DEMONSTRATION",
  "L’AMBITION": "THE GOAL",
  SCÉNARIO: "SCENARIO",
  "LES RÉSULTATS": "THE RESULTS",
  "GIT · INTÉGRATION LOGICIELLE · INTELLIGENCE ARTIFICIELLE":
    "GIT · SOFTWARE INTEGRATION · ARTIFICIAL INTELLIGENCE",
  "Graphe de commits Git": "Git commit graph",
  "Graphe conventionnel main/feature avec merge, courbes raccordées aux bords des commits. Introduire le problème sans présenter le produit.":
    "Conventional main/feature graph with a merge. Introduce the problem without revealing the product.",
  "Demander qui a déjà lancé un rebase vendredi à 17 h. Terminal fictif.":
    "Ask who has started a rebase at 5 pm on Friday. Fictional terminal.",
  "Graphe upstream/main et fork/main, trois merges successifs, conflits orange, apparition progressive, sans légende. Courbes raccordées à la périphérie des commits.":
    "Upstream and fork graph: three successive merges, orange conflicts, progressive reveal, no legend. Curves meet commit boundaries.",
  "Git détecte des incompatibilités textuelles, pas les intentions.":
    "Git detects textual incompatibilities, not intent.",
  "Extraits simplifiés.": "Simplified excerpts.",
  "Conflit reconstitué, à vérifier expérimentalement.":
    "Reconstructed conflict; experimental verification pending.",
  "Faire identifier la fuite par le public avant révélation. Compilation hypothétique.":
    "Ask the audience to identify the leak before revealing it. Compilation is hypothetical.",
  "Préserver les intentions. Résolution théorique.":
    "Preserve intent. Illustrative resolution.",
  "Révéler le produit maintenant.": "Reveal the product now.",
  "Une fusion automatique peut introduire une régression. Pas de réparation automatique hors conflit.":
    "An automatic merge can introduce a regression. No automatic repair outside conflicts.",
  "resolve laisse la continuation native à l’utilisateur.":
    "resolve leaves native continuation to the user.",
  "Mode interactif par défaut, analyse préalable en lecture seule.":
    "Interactive by default; preliminary read-only analysis.",
  "Tâches planifiées, CI, tests, rapports. Contrôles d’intégrité maintenus.":
    "Scheduled jobs, CI, tests, reports. Integrity checks remain.",
  "Validation facultative. Pas de garantie sémantique ni de sandbox système pour les commandes du modèle.":
    "Optional validation. No semantic guarantee or OS sandbox for model commands.",
  "Audit local potentiellement sensible. Moins de divination, plus de traçabilité.":
    "Local audit may contain sensitive data. Less guesswork, more traceability.",
  "Probe vérifie la compatibilité technique, pas la qualité.":
    "Probe checks technical compatibility, not quality.",
  "Six cibles de compilation, distinguer qualification et disponibilité.":
    "Six build targets; distinguish qualification from availability.",
  "État de main au 5 décembre 2026. Moins de promesses, plus de qualification.":
    "Main as of December 5, 2026. Fewer promises, more evidence.",
  "Introduire le scénario C : stock disponible et minimum de commande. Les deux rebases utilisent une fixture, pas un modèle réel.":
    "Introduce the C scenario: available stock and minimum order quantity. Both rebases use a fixture, not a real model.",
  "Montrer le conflit natif, les trois fichiers, la proposition et la reprise de Git. Les trois contrôles finaux donnent 0, 0, 1.":
    "Show the native conflict, three files, proposal and Git continuation. The final three checks return 0, 0, 1.",
  "Montrer l’analyse, la première proposition qui ignore le stock réservé, le feedback de révision, puis le diff corrigé et son acceptation. Le check utilisateur n’est pas demandé ; les trois contrôles sont exécutés après intégration.":
    "Show analysis, the first proposal ignoring reserved stock, revision feedback, corrected diff and acceptance. No user check was requested; three checks run after integration.",
  "L’audit correspond au rebase automatique. Succès, intégration terminée, validation finale non demandée. Le journal détaillé montre la décision automatique, les appels et les diffs des trois fichiers.":
    "The audit is from the automatic rebase. Success, integration complete, final validation not requested. The detailed journal shows the automatic decision, calls and diffs of three files.",
  "Conclusion : la fixture montre le parcours utilisateur, pas les performances d’un modèle réel. Les trois contrôles ne couvrent pas les huit tests du scénario.":
    "The fixture demonstrates the user experience, not real model performance. Three checks do not cover all eight scenario tests.",
  "Rappeler les démonstrations de la partie II et la fuite mémoire de la partie I.":
    "Recall the Part II demos and Part I memory leak.",
  "Construire des historiques Git synthétiques et définir les attentes avant la résolution.":
    "Construct synthetic Git histories and define expectations before resolution.",
  "Les références et tests cachés ne sont pas montés pendant la résolution. Les fixtures publiques peuvent néanmoins être connues du modèle.":
    "References and hidden tests are not mounted during resolution. Public fixtures may nevertheless be known to the model.",
  "Qualification documentée du corpus, distincte des résultats des modèles.":
    "Documented corpus qualification, separate from model results.",
  "Reprendre le scénario C montré en partie II : migration d’API, niveau 3.":
    "Revisit the C scenario from Part II: API migration, level 3.",
  "La signature seule ne suffit pas : tous les appelants et les règles doivent rester cohérents.":
    "The signature alone is not enough: all callers and rules must remain consistent.",
  "Contrôle négatif ignore-held ; exemple de test fonctionnel, pas un échec observé de modèle.":
    "Negative control ignore-held; functional test example, not an observed model failure.",
  "Le délai augmente entre tentatives ; le budget doit tenir compte du délai réellement calculé.":
    "Delay increases between attempts; the budget must account for the actual computed delay.",
  "Reconstitution pédagogique, pas le diff exact. Le contrôle doit utiliser le délai calculé et non le délai de base.":
    "Illustration, not the exact diff. Check the computed delay, not the base delay.",
  "Le contrôle négatif base-delay-budget illustre ce piège. Le rapport ne prouve pas que Gemini a commis précisément cette erreur.":
    "Negative control base-delay-budget illustrates this trap. The report does not establish that Gemini made this exact mistake.",
  "Corpus synthétique, difficultés 1 à 4.":
    "Synthetic corpus, difficulty levels 1–4.",
  "Une seule répétition par cas et modèle. Identifiants exacts dans le rapport.":
    "One repetition per case and model. Exact identifiers in the report.",
  "Succès bout en bout sur tous les essais planifiés, y compris les contrôles sans conflit.":
    "End-to-end success across all planned runs, including clean controls.",
  "008 merge : index non résolu, retry.cpp et retry.hpp. 009 rebase : résolution interrompue. Cause précise du 008 rebase non établie.":
    "008 merge: unresolved index, retry.cpp and retry.hpp. 009 rebase: resolution interrupted. Exact cause of 008 rebase failure not established.",
  "Durées des succès uniquement ; tokens sur mesures complètes. Comparaison descriptive, pas de supériorité statistique.":
    "Successful durations only; tokens from complete measurements. Descriptive comparison, not statistical superiority.",
  "Source : report.html, campagne du 5 décembre 2026, corpus a8f4248db4a1f0ee7ed2, binaire 1dfc56e75fae96c9a622.":
    "Source: report.html, December 5, 2026 campaign, corpus a8f4248db4a1f0ee7ed2, binary 1dfc56e75fae96c9a622.",
};
const keys = Object.keys(dictionary).sort((a, b) => b.length - a.length);
const originals = new WeakMap();
function translate(s) {
  if (language === "fr") return s;
  if (Object.hasOwn(dictionary, s)) return dictionary[s];
  return keys.reduce((v, k) => v.split(k).join(dictionary[k]), s);
}
function localize() {
  document.documentElement.lang = language;
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  let n;
  while ((n = walker.nextNode())) {
    if (n.parentElement.closest("script,style,#terminal")) continue;
    let record = originals.get(n);
    if (!record || n.nodeValue !== record.last)
      record = { source: n.nodeValue, last: n.nodeValue };
    let value =
      language === "en" && n.parentElement.dataset.en
        ? n.parentElement.dataset.en
        : translate(record.source);
    if (n.nodeValue !== value) n.nodeValue = value;
    record.last = value;
    originals.set(n, record);
  }
  for (const root of partSections) {
    root.querySelectorAll("[data-jump] optgroup").forEach((group, index) => {
      group.label = partLabel(index);
    });
  }
  document.getElementById("language-select").value = language;
}
function setLanguage(l) {
  language = l;
  localize();
}
document.getElementById("language-select").onchange = (e) =>
  setLanguage(e.target.value);
let queued = false;
new MutationObserver(() => {
  if (!queued) {
    queued = true;
    queueMicrotask(() => {
      queued = false;
      localize();
    });
  }
}).observe(document.body, {
  subtree: true,
  childList: true,
  characterData: true,
});
localize();
