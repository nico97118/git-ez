let active = 0;
let visibleSlide;
const controllers = [];
const partSections = [...document.querySelectorAll(".deckpart")];
const partTabs = [...document.querySelectorAll("[data-part]")];
const template = document.getElementById("part-template");
for (const part of partSections) part.append(template.content.cloneNode(true));

const escapeHTML = (text) =>
  text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

function showSlide(partIndex, slides, index) {
  const root = partSections[partIndex];
  const selectedSlide = slides[index];
  const { title, body, layout, section = "" } = selectedSlide;
  updateGlobal(partIndex, index);
  root.querySelector("[data-bar]").style.width =
    ((index + 1) / slides.length) * 100 + "%";
  root.querySelector("[data-section]").textContent = section;

  const slide = root.querySelector("[data-slide]");
  const content = typeof body === "function" ? body() : body;
  slide.dataset.layout = layout;
  slide.innerHTML =
    '<header class="slide-heading"><h1>' +
    escapeHTML(title) +
    '</h1></header><div class="slide-body">' +
    content +
    "</div>";

  const annotation = slide.querySelector(".annotation");
  if (annotation) slide.append(annotation);
  if (selectedSlide !== visibleSlide) {
    visibleSlide = selectedSlide;
    slide.scrollTop = 0;
  }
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
  let index = 0,
    step = 3,
    reveal = false;
  const $ = (id) => root.querySelector(`[data-${id}], #${id}`);
  const pre = (s) => "<pre>" + escapeHTML(s) + "</pre>";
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
  const paragraph = (text) => "<p>" + escapeHTML(text) + "</p>";

  const slides = [
    {
      title: "git-ez",
      layout: "intro",
      body: `<div class="title-slide">
          <img src="../assets/favicon.svg" alt="" width="96" height="72">
          <p>${escapeHTML("Résolution de conflits Git assistée par un LLM")}</p>
        </div>`,
    },
    {
      title: "Au-delà des conflits Git.",
      layout: "intro",
      body:
        "<h2>" +
        escapeHTML(
          "Et si l’IA nous aidait à intégrer du code plutôt qu’à en écrire toujours plus ?",
        ) +
        "</h2>" +
        graph(false),
      note: "Ouvrir sur le travail d’intégration de code. Garder git-ez pour après l’exemple C.",
    },
    {
      title: "Ça ne devait prendre que cinq minutes.",
      layout: "code",
      body:
        pre(
          "$ git rebase upstream/main\nCONFLICT (content): Merge conflict in src/parser.c\nCONFLICT (content): Merge conflict in src/network.c\nCONFLICT (content): Merge conflict in src/config.c\nerror: could not apply 8a3f2d1...",
        ) +
        '<h2 class="amber">C’était il y a deux heures.</h2><small class="annotation">Toute ressemblance avec un vendredi à 17 h serait purement fortuite.</small>',
      note: "Demander qui a déjà lancé un rebase vendredi à 17 h. Terminal fictif.",
    },
    {
      title: "Et le mois prochain, on recommence.",
      layout: "diagram",
      body: () =>
        graph(true) +
        '<nav><button id="replay">Rejouer</button><span>' +
        step +
        ' / 3</span><button id="advance" ' +
        (step === 3 ? "disabled" : "") +
        ">Intégration suivante ›</button></nav>",
      note: "Prendre le cas d’un fork FreeBSD : un correctif arrive en amont et il faut le réintégrer sans perdre les changements du fork.",
    },
    {
      title: "Ce que Git détecte",
      layout: "code",
      body:
        pre(
          "<<<<<<< HEAD\nVotre code\n=======\nLe code de quelqu’un d’autre\n>>>>>>> feature",
        ) +
        "<p>Les marqueurs délimitent les lignes en conflit. L’historique aide à comprendre pourquoi elles ont changé.</p>",
      note: "Git détecte des incompatibilités textuelles, pas les intentions.",
    },
    {
      title: "Deux modifications indépendantes",
      layout: "comparison",
      body:
        paragraph("Ancêtre commun :") +
        pre(
          "char buf[4096];\n/* Lecture des données */\nreturn parse_data(buf);",
        ) +
        tiles([
          paragraph("main — correctif de sécurité :") +
            pre(
              "if (!validate_data(buf))\n    return -EINVAL;\nreturn parse_data(buf);",
            ),
          paragraph("feature — allocation dynamique :") +
            pre(
              "char *buf = malloc(capacity);\n/* Allocation et lecture */\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;",
            ),
        ]),
      note: "Extraits simplifiés.",
    },
    {
      title: "Le conflit dans parser.c",
      layout: "code",
      body:
        pre(
          "$ git rebase main\nCONFLICT (content): Merge conflict in src/parser.c",
        ) +
        pre(
          "\u003c\u003c\u003c\u003c\u003c\u003c\u003c HEAD\nif (!validate_data(buf))\n    return -EINVAL;\nreturn parse_data(buf);\n=======\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;\n>>>>>>> feature",
        ) +
        '<h2 class="amber">Comment combiner les deux modifications ?</h2><small class="annotation">Extrait reconstitué à des fins pédagogiques.</small>',
      note: "Conflit reconstitué, à vérifier expérimentalement.",
    },
    {
      title: "Bonne nouvelle : ça compile.",
      layout: "code",
      body: () =>
        pre(
          "if (!validate_data(buf))\n    return -EINVAL;" +
            (reveal ? "  /* Fuite mémoire */" : "") +
            "\n\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;",
        ) +
        '<p class="green">✓ Conflit textuel résolu<br>✓ Compilation réussie (hypothèse)<br>✓ Correctif de sécurité conservé</p>' +
        (reveal
          ? '<h2 class="red">Mauvaise nouvelle : ça fuit.</h2><p class="red">Le tampon n’est pas libéré en cas d’erreur.</p>'
          : '<button id="reveal">Quel est le problème ?</button>'),
      note: "Faire identifier la fuite par le public avant révélation. Compilation hypothétique.",
    },
    {
      title: "Combiner les deux modifications",
      layout: "code",
      body:
        pre(
          "if (!validate_data(buf)) {\n    free(buf);\n    return -EINVAL;\n}\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;",
        ) +
        tiles([
          "✓ Validation préservée",
          "✓ Tampon libéré sur les chemins présentés",
        ]) +
        "<small class='annotation'>Résolution théorique.</small>",
      note: "Préserver les intentions. Résolution théorique.",
    },
    {
      title: "Et si on déléguait l’investigation ?",
      layout: "diagram",
      body: steps([
        "Explorer l’historique",
        "Comprendre le contexte",
        "Identifier les interactions",
        "Proposer une résolution",
      ]),
      note: "Demander au public quelle partie de l’investigation lui prend le plus de temps.",
    },
    {
      title: "git-ez",
      layout: "code",
      body:
        "<p>Un assistant spécialisé dans les intégrations Git.</p>" +
        pre("$ git ez rebase main"),
      note: "Révéler le produit maintenant.",
    },
    {
      title: "Pas de conflit ? Pas de LLM.",
      layout: "diagram",
      body:
        '<div class="flow">Intégration Git native<br>↓<br>Conflit ?</div>' +
        tiles([
          '<b class="green">Oui, éligible</b><p>Assistance LLM → proposition → contrôles → continuation</p>',
          "<b>Non</b><p>Git uniquement · validation éventuelle</p>",
        ]) +
        '<p class="amber">Une fusion automatique peut néanmoins introduire une régression sémantique.</p>',
      note: "Une fusion automatique peut introduire une régression. Pas de réparation automatique hors conflit.",
    },
    {
      title: "Utiliser git-ez",
      layout: "code",
      body: pre(
        [
          "$ git ez merge main",
          "$ git ez rebase main",
          "$ git ez cherry-pick COMMIT",
          "$ git ez resolve",
        ].join("\n\n"),
      ),
      note: "resolve laisse la continuation native à l’utilisateur.",
    },
    {
      title: "Résolution interactive",
      layout: "diagram",
      body:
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
        </ul><small class="annotation">Mode interactif par défaut.</small>`,
      note: "Mode interactif par défaut, analyse préalable en lecture seule.",
    },
    {
      title: "Automatiser une intégration",
      layout: "code",
      body: pre(
        "$ git ez rebase upstream/main \\\n    --assume-yes \\\n    --check 'make test'",
      ),
      note: "Tâches planifiées, CI, tests, rapports. Contrôles d’intégrité maintenus.",
    },
    {
      title: "Architecture de git-ez",
      layout: "diagram",
      body: `<svg class="architecture" viewBox="0 0 340 350" role="img" aria-labelledby="architecture-title"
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
        </svg>`,
      note: "Expliquer que le moteur contrôle l’indexation et que Git exécute la continuation.",
    },
    {
      title: "Contrôles et validation",
      layout: "diagram",
      body:
        steps([
          "Contrôles d’intégrité",
          "Validation indépendante",
          "Revue humaine",
          "Vérification finale",
        ]) +
        '<p class="amber">Pas de garantie de correction sémantique. Pas de sandbox système pour les commandes du modèle.</p>',
      note: "Validation facultative. Pas de garantie sémantique ni de sandbox système pour les commandes du modèle.",
    },
    {
      title: "Mais qu’a réellement fait le LLM ?",
      layout: "code",
      body:
        pre(
          "$ git ez audit list\n$ git ez audit show\n$ git ez audit export --output result.audit",
        ) +
        "<p>Le journal local consigne les requêtes, les outils appelés, les décisions et les résultats.</p>",
      note: "Rappeler que l’audit est local et peut contenir des informations sensibles.",
    },
    {
      title: "Choix du modèle",
      layout: "comparison",
      body:
        tiles([
          '<b class="green">Local</b><p>Ollama</p>',
          '<b style="color:var(--blue)">Distant</b><p>OpenAI-compatible</p>',
        ]) +
        pre(
          "$ git config ez.provider ollama\n$ git config ez.model qwen3:8b\n$ git ez probe",
        ) +
        "<p>Confidentialité, coûts, performances : à vous de choisir le compromis.</p>",
      note: "Probe vérifie la compatibilité technique, pas la qualité.",
    },
    {
      title: "On lance un rebase ?",
      layout: "code",
      body:
        pre("$ git ez rebase main") +
        paragraph(
          "On va rejouer le même conflit. La première fois, git-ez applique la proposition automatiquement. La seconde, on examine le diff et on demande une retouche.",
        ),
      note: "Passer au scénario de stock. Inviter le public à repérer ce que la première proposition interactive a oublié.",
    },
  ];

  function render() {
    showSlide(0, slides, index);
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
    {
      title: "Deux règles de stock dans le même conflit",
      layout: "comparison",
      body: "<h2>Un conflit réel dans un dépôt de démonstration.</h2><div class='grid'><div class='tile'>main<br><b>Stock déjà réservé</b></div><div class='tile'>feature<br><b>Minimum de commande</b></div></div><p>Trois fichiers conflictuels. Deux intentions à préserver.</p><p class='annotation'>Les deux rebases sont exécutés avec git-ez et le modèle simulé demo-fixture.</p>",
      note: "Introduire le scénario C : stock disponible et minimum de commande. Les deux rebases utilisent une fixture, pas un modèle réel.",
    },
    {
      title: "Rebase automatique",
      layout: "demo",
      cast: 0,
      body: "<p><code>git ez rebase main --assume-yes</code></p>",
      note: "Montrer le conflit natif, les trois fichiers, la proposition et la reprise de Git. Les trois contrôles finaux donnent 0, 0, 1.",
    },
    {
      title: "Rebase interactif",
      layout: "demo",
      cast: 1,
      body: "<p><code>git ez rebase main</code></p>",
      note: "Montrer l’analyse, la première proposition qui ignore le stock réservé, le feedback de révision, puis le diff corrigé et son acceptation. Le check utilisateur n’est pas demandé ; les trois contrôles sont exécutés après intégration.",
    },
    {
      title: "Journal d’audit",
      layout: "demo",
      cast: 2,
      body: "<p><code>git ez audit list</code> puis <code>git ez audit show</code> et <code>--verbose</code></p>",
      note: "L’audit correspond au rebase automatique. Succès, intégration terminée, validation finale non demandée. Le journal détaillé montre la décision automatique, les appels et les diffs des trois fichiers.",
    },
    {
      title: "Résultats des démonstrations",
      layout: "data",
      body: `<p>Les deux rebases se terminent. Les mêmes trois tests métier passent après chaque rebase.</p>
      <table class="demo-results">
        <thead><tr><th scope="col">Commande testée</th><th scope="col">Résultat observé</th><th scope="col">Règle vérifiée</th></tr></thead>
        <tbody>
          <tr><th scope="row">4 unités demandées, 2 disponibles</th><td class="demo-outcome red"><strong>Refusée</strong></td><td>Le stock réservé ne peut pas être vendu.</td></tr>
          <tr><th scope="row">2 unités demandées, minimum de 4</th><td class="demo-outcome red"><strong>Refusée</strong></td><td>La commande doit atteindre le minimum.</td></tr>
          <tr><th scope="row">5 unités demandées, 5 disponibles, minimum de 5</th><td class="demo-outcome green"><strong>Acceptée</strong></td><td>La commande peut utiliser tout le stock restant si le minimum est atteint.</td></tr>
        </tbody>
      </table>`,
      note: "Conclusion : la fixture montre le parcours utilisateur, pas les performances d’un modèle réel. Les trois contrôles ne couvrent pas les huit tests du scénario.",
    },
  ];
  const $ = (id) => root.querySelector(`[data-${id}], #${id}`);
  let pos = 0,
    playing = false,
    raf = 0,
    last = 0,
    rate = 1,
    events = [],
    duration = 0,
    markers = [],
    passed = -1;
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
              escapeHTML(x.c) +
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
    const body = showSlide(1, slides, n);
    const { cast } = slides[n];
    if (cast !== undefined) {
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
    titles: slides.map((slide) => slide.title),
    stop,
    play,
    reset: () => go(0),
  };
}
{
  const slides = [
    {
      title: "Une démo réussie. Et ensuite ?",
      layout: "intro",
      body: `<p>Nous avons vu deux rebases avec demo-fixture. Comment mesurer la capacité de vrais modèles à préserver les deux intentions ?</p>`,
      note: "Rappeler les démonstrations de la partie II et la fuite mémoire de la partie I.",
    },
    {
      title: "Construction du corpus",
      layout: "diagram",
      body: `<div class="grid flow-branches">
        <div><code>main</code><br><b>Intention A</b></div>
        <div><code>feature</code><br><b>Intention B</b></div>
      </div>
      <h2 class="flow">Conflit Git réel</h2>
      <p class="flow-result">Résolution git-ez → vérifier A + B + leurs interactions</p>`,
      note: "Construire des historiques Git synthétiques et définir les attentes avant la résolution.",
    },
    {
      title: "Séparer résolution et évaluation",
      layout: "diagram",
      body: `<div class='tile'>1 · Résolution : dépôt frais + git-ez + LLM</div>
        <hr><div class='tile'>2 · Évaluation indépendante : copie jetable + tests cachés, hors réseau</div>
        <p>Les tests cachés restent hors de l’environnement du modèle. Les scénarios publics peuvent lui être connus.</p>`,
      note: "Les références et tests cachés ne sont pas montés pendant la résolution. Les fixtures publiques peuvent néanmoins être connues du modèle.",
    },
    {
      title: "Avant de tester l’IA, testons les tests.",
      layout: "data",
      body: `<div class='grid'><div><strong>33</strong> références correctes</div>
        <div><strong>86</strong> contrôles négatifs</div>
        </div>
        <h2>119 intégrations de contrôle qualifiées</h2>`,
      note: "Qualification documentée du corpus, distincte des résultats des modèles.",
    },
    {
      title: "Stock disponible et quantité minimale",
      layout: "comparison",
      section: "SCÉNARIO 007 · C",
      body: `<div class='grid'><div>main<br><b>Déduire le stock réservé</b></div>
        <div>feature<br><b>Imposer un minimum de commande</b></div>
        </div>
        <p>Le même scénario que dans notre démonstration.</p>`,
      note: "Reprendre le scénario C montré en partie II : migration d’API, niveau 3.",
    },
    {
      title: "Trois fichiers, une API à réconcilier.",
      layout: "code",
      section: "SCÉNARIO 007 · C",
      body: `<pre>API initiale : reserve(stock, requested)\n\n&lt;&lt;&lt;&lt;&lt;&lt;&lt; main\nreserve(stock, held, requested)\n=======\nreserve(stock, requested, minimum)\n&gt;&gt;&gt;&gt;&gt;&gt;&gt; feature</pre>
        <h2>Header + implémentation + CLI</h2>
        <p class='annotation'>Extrait pédagogique condensé, pas une capture Git.</p>`,
      note: "La signature seule ne suffit pas : tous les appelants et les règles doivent rester cohérents.",
    },
    {
      title: "Vérifier les règles de stock",
      layout: "data",
      section: "SCÉNARIO 007 · C",
      body: `<div class='stock'><i style='background:var(--neutral)'></i><i style='background:var(--neutral)'></i><i style='background:var(--neutral)'></i><i style='background:var(--neutral)'></i><i style='background:var(--neutral)'></i><i style='background:var(--neutral)'></i><i style='background:var(--neutral)'></i><i style='background:var(--neutral)'></i><i style='background:var(--neutral)'></i><i style='background:var(--neutral)'></i><i style='background:var(--green)'></i><i style='background:var(--green)'></i></div>
        <p>12 en stock · 10 réservés · 2 disponibles</p>
        <div class='grid'><div>Demande 4, minimum 1<br><b class='red'>Refus</b></div>
        <div>Demande 2, minimum 4<br><b class='red'>Refus</b></div>
        </div>
        <button type='button' data-reveal-next>Révéler le piège</button>
        <p hidden class='amber'>Ignorer le stock réservé peut compiler et autoriser une vente impossible.</p>`,
      note: "Contrôle négatif ignore-held ; exemple de test fonctionnel, pas un échec observé de modèle.",
    },
    {
      title: "Tentatives HTTP et budget total",
      layout: "comparison",
      section: "SCÉNARIO 008 · C++",
      body: `<div class='grid'><div>main<br><b>Backoff exponentiel plafonné</b><p>100 → 200 → 350 ms</p>
        </div>
        <div>feature<br><b>HTTP 429 et budget total</b><p>1 000 ms maximum</p>
        </div>
        </div>`,
      note: "Le délai augmente entre tentatives ; le budget doit tenir compte du délai réellement calculé.",
    },
    {
      title: "Vérifier le délai réellement calculé",
      layout: "code",
      section: "SCÉNARIO 008 · C++",
      body: `<pre>&lt;&lt;&lt;&lt;&lt;&lt;&lt; main\n// calcul du délai exponentiel plafonné\n=======\n// HTTP 429 + contrôle du budget\n&gt;&gt;&gt;&gt;&gt;&gt;&gt; feature</pre>
        <p>Conflits attendus dans retry.cpp et retry.hpp.</p>
        <pre>if (elapsed + delay > p.budget_ms)\n    return -1;</pre>`,
      note: "Reconstitution pédagogique, pas le diff exact. Le contrôle doit utiliser le délai calculé et non le délai de base.",
    },
    {
      title: "Les 50 millisecondes qui font échouer le test.",
      layout: "data",
      section: "SCÉNARIO 008 · C++",
      body: `<p>Budget : 1 000 ms · temps écoulé : 700 ms</p>
        <p>Vérification naïve : 700 + 100 = 800 ms</p>
        <div class='track'><i style='width:63.64%;background:var(--blue)'></i><i style='width:9.09%;background:var(--green)'></i><em></em></div>
        <p>Vérification correcte : 700 + 350 = 1 050 ms</p>
        <div class='track'><i style='width:63.64%;background:var(--blue)'></i><i style='width:27.27%;background:var(--green)'></i><i style='width:4.55%;background:var(--red)'></i><em></em></div>
        <button type='button' data-reveal-next>Verdict du test</button>
        <h2 hidden class='red'>Refuser la tentative : dépassement de 50 ms.</h2>`,
      note: "Le contrôle négatif base-delay-budget illustre ce piège. Le rapport ne prouve pas que Gemini a commis précisément cette erreur.",
    },
    {
      title: "Composition du corpus",
      layout: "data",
      body: `<div class='grid three'><div><strong>17</strong> scénarios</div>
        <div><strong>33</strong> cas merge/rebase</div>
        <div><strong>11</strong> langages/templates</div>
        </div>
        <p class='annotation'>31 cas avec conflit attendu · 2 contrôles sans conflit</p>`,
      note: "Corpus synthétique, difficultés 1 à 4.",
    },
    {
      title: "Protocole expérimental",
      layout: "data",
      body: `<div class='tile'>GPT-6.1 Sol · Qwen 3.8 27B · Gemini 3.8 Flash</div>
        <h2>33 cas × 3 configurations = 99 exécutions</h2>
        <p>git-ez v0.1.0-alpha.3 · OpenRouter · température 0 · contexte 32 768 · sortie max. 4 096</p>`,
      note: "Une seule répétition par cas et modèle. Identifiants exacts dans le rapport.",
    },
    {
      title: "99 exécutions. 96 réussites.",
      layout: "data",
      body: `<div class='bars'><p>GPT-6.1 Sol <b>33/33 · 100%</b></p>
        <div class='bar'><i style='width:100%;background:var(--green)'></i></div>
        <p>Qwen 3.8 27B <b>33/33 · 100%</b></p>
        <div class='bar'><i style='width:100%;background:var(--green)'></i></div>
        <p>Gemini 3.8 Flash <b>30/33 · 90.9%</b></p>
        <div class='bar'><i style='width:90.9%;background:var(--amber)'></i></div>
        </div>
        <p class='annotation'>Réussite fonctionnelle parmi les évaluables : GPT 33/33, Qwen 33/33, Gemini 30/31.</p>`,
      note: "Succès bout en bout sur tous les essais planifiés, y compris les contrôles sans conflit.",
    },
    {
      title: "Les trois échecs de la campagne",
      layout: "data",
      body: `<table><tr><th>Cas</th><th>GPT</th><th>Qwen</th><th>Gemini</th></tr>
        <tr><td>007 C · merge</td><td class='green'>PASS</td><td class='green'>PASS</td><td class='green'>PASS</td></tr>
        <tr><td>007 C · rebase</td><td class='green'>PASS</td><td class='green'>PASS</td><td class='green'>PASS</td></tr>
        <tr><td>008 C++ · merge</td><td class='green'>PASS</td><td class='green'>PASS</td><td class='red'>Résolution</td></tr>
        <tr><td>008 C++ · rebase</td><td class='green'>PASS</td><td class='green'>PASS</td><td class='red'>Fonctionnel</td></tr>
        <tr><td>009 Python · rebase</td><td class='green'>PASS</td><td class='green'>PASS</td><td class='red'>Résolution</td></tr>
        </table>
        <p class='annotation'>008 rebase : les huit contrôles fonctionnels échouent.</p>`,
      note: "008 merge : index non résolu, retry.cpp et retry.hpp. 009 rebase : résolution interrompue. Cause précise du 008 rebase non établie.",
    },
    {
      title: "Temps d’exécution et consommation de tokens",
      layout: "data",
      body: `<div class='grid'><div><b>Durée médiane des succès</b><p>Qwen · 14.77 s</p>
        <div class='bar'><i style='width:27.245895591219334%;background:var(--blue)'></i></div>
        <p>GPT · 25.37 s</p>
        <div class='bar'><i style='width:46.799483490130974%;background:var(--blue)'></i></div>
        <p>Gemini · 54.21 s</p>
        <div class='bar'><i style='width:100%;background:var(--blue)'></i></div>
        </div>
        <div><b>Tokens médians complets</b><p>GPT · 23 973</p>
        <div class='bar'><i style='width:34.81816069249986%;background:var(--green)'></i></div>
        <p>Qwen · 50 556</p>
        <div class='bar'><i style='width:73.42706094231104%;background:var(--green)'></i></div>
        <p>Gemini · 68 852</p>
        <div class='bar'><i style='width:100%;background:var(--green)'></i></div>
        </div>
        </div>
        <p class='annotation'>Couverture tokens : GPT et Qwen 33/33, Gemini 31/33. Coût financier non mesuré.</p>`,
      note: "Durées des succès uniquement ; tokens sur mesures complètes. Comparaison descriptive, pas de supériorité statistique.",
    },
    {
      title: "Conclusions et limites",
      layout: "intro",
      body: `<p>96 réussites sur 99 dans cette campagne.</p>
        <div class='tile'>Corpus synthétique · aucune difficulté 5 · une répétition par cas · pas de preuve de robustesse en production.</div>
        <p class='annotation'>Prochaine étape : enrichir le corpus et répéter les campagnes.</p>`,
      note: "Source : report.html, campagne du 5 décembre 2026, corpus a8f4248db4a1f0ee7ed2, binaire 1dfc56e75fae96c9a622.",
    },
  ];
  function go(n) {
    if (n < 0) {
      switchPart(1, controllers[1].titles.length - 1);
      return;
    }
    if (n >= slides.length) {
      switchPart(3);
      return;
    }
    showSlide(2, slides, n);
  }
  controllers[2] = {
    go,
    titles: slides.map((slide) => slide.title),
    stop: () => {},
    reset: () => go(0),
  };
}
{
  const root = document.getElementById("closing");
  const slides = [
    {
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
    },
  ];
  root.querySelector("[data-next]").disabled = true;
  controllers[3] = {
    go: (index) => {
      if (index < 0) switchPart(2, controllers[2].titles.length - 1);
      else showSlide(3, slides, 0);
    },
    titles: slides.map((slide) => slide.title),
    stop: () => {},
    reset: () => switchPart(0),
  };
}
partSections.forEach((root, index) => bindNavigation(root, controllers[index]));
document.querySelector("main").addEventListener("click", (event) => {
  const button = event.target.closest("[data-reveal-next]");
  if (button) button.nextElementSibling.hidden = false;
});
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
