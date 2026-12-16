let active = 0;
let visibleSlide;
const controllers = [];
let experienceIntro, automaticIntro, technicalSlides;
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
// Sequential navigation may consume an internal slide step before changing slides.
function navigate(part, index, direction) {
  if (part.stepFragment?.(direction)) return;
  part.go(index + direction, direction);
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
    navigate(part, Number(jump.selectedOptions[0].dataset.slideIndex), -1);
  root.querySelector("[data-next]").onclick = () =>
    navigate(part, Number(jump.selectedOptions[0].dataset.slideIndex), 1);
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
    step = 0,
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
        '<h2 class="amber">C’était il y a deux heures.</h2>',
      note: "Terminal fictif.",
    },
    {
      title: "Et le mois prochain, on recommence.",
      layout: "diagram",
      body: () => graph(true),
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
          : ""),
      note: "Faire identifier la fuite par le public avant révélation. Compilation hypothétique.",
    },
    {
      title: "Combiner les deux modifications",
      layout: "code",
      body:
        pre(
          "if (!validate_data(buf)) {\n    free(buf);\n    return -EINVAL;\n}\nint ret = parse_data(buf);\nfree(buf);\nreturn ret;",
        ).replace("free(buf);", '<span class="amber">free(buf);</span>') +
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
      title: 'Et si Git pouvait demander de l’aide ?',
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 640 180" role="img" font-family="system-ui,sans-serif"><rect x="15" y="35" width="260" height="110" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.5"/><rect x="365" y="35" width="260" height="110" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><g font-family="monospace"><text x="145" y="66" font-size="18" fill="var(--text)" text-anchor="middle">git rebase main</text><text x="495" y="66" font-size="18" fill="var(--text)" text-anchor="middle">git <tspan fill="var(--green)" font-weight="600">ez<animate attributeName="opacity" from="0" to="1" dur="0.65s" begin="0.25s" fill="freeze"/></tspan> rebase main</text></g><text x="145" y="96" font-size="15" fill="var(--red)" text-anchor="middle" font-weight="600" data-en="CONFLICT">CONFLIT</text><text x="145" y="120" font-size="12" fill="var(--muted)" text-anchor="middle" data-en="Manual investigation">Investigation manuelle</text><text x="495" y="96" font-size="15" fill="var(--green)" text-anchor="middle" font-weight="600" data-en="Assisted resolution">Résolution assistée</text><text x="495" y="120" font-size="12" fill="var(--muted)" text-anchor="middle" data-en="Developer retains control">Le développeur garde la main</text><path d="M290 90H348L338 82M348 90L338 98" fill="none" stroke="var(--green)" stroke-width="1.6"/></svg>`,
      note: 'Révéler git-ez par la commande, puis passer à son usage.',
    },
  ];
  experienceIntro = [
    {
      title: "Utiliser git-ez",
      layout: "code",
      body: pre(
        [
          "$ git -C ../app ez merge main",
          "$ git ez rebase main",
          "$ git ez cherry-pick COMMIT",
          "$ git ez revert COMMIT",
          "$ git ez stash pop",
          "$ git ez resolve",
        ].join("\n"),
      ) + `<small class="annotation" data-en="git ez resolve stages accepted changes. You continue the Git operation yourself.">git ez resolve indexe les modifications acceptées. Vous poursuivez vous-même l’opération Git.</small>`,
      note: "resolve laisse la continuation native à l’utilisateur.",
    },
    {
      title: "Résolution interactive",
      layout: "diagram",
      body: `<svg class="interactive-flow" viewBox="0 0 690 250" role="img" aria-labelledby="interactive-flow-title" font-family="system-ui, sans-serif" fill="currentColor" text-anchor="middle">
          <title id="interactive-flow-title" data-en="Interactive resolution workflow">Parcours de résolution interactive</title>
          <defs>
            <marker id="interactive-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M0 0 L8 4 L0 8 Z" fill="var(--muted)"/></marker>
            <marker id="interactive-revise" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M0 0 L8 4 L0 8 Z" fill="var(--amber)"/></marker>
          </defs>
          <g fill="var(--surface)" stroke="var(--line)" stroke-width="1.5">
            <rect x="5" y="12" width="155" height="58" rx="4"/>
            <rect x="180" y="12" width="155" height="58" rx="4"/>
            <rect x="355" y="12" width="155" height="58" rx="4"/>
            <rect x="530" y="12" width="155" height="58" rx="4"/>
          </g>
          <g font-size="14" font-weight="600">
            <text x="82.5" y="34" data-en="Analysis">Analyse</text>
            <text x="257.5" y="34" data-en="Guidance">Orientation</text>
            <text x="432.5" y="34" data-en="Proposal">Proposition</text>
            <text x="607.5" y="34" data-en="Validation">Validation</text>
          </g>
          <g fill="var(--muted)" font-size="11">
            <text x="82.5" y="52" data-en="Understand before editing">Comprendre avant d’éditer</text>
            <text x="257.5" y="52" data-en="Provide context">Apporter du contexte</text>
            <text x="432.5" y="52" data-en="Edit files">Modifier les fichiers</text>
            <text x="607.5" y="52" data-en="Run --check if set">Lancer --check si prévu</text>
          </g>
          <g fill="none" stroke="var(--muted)" stroke-width="1.5" marker-end="url(#interactive-arrow)">
            <path d="M160 41 H180"/><path d="M335 41 H355"/><path d="M510 41 H530"/>
            <path d="M607.5 70 V95"/>
            <path d="M545 125 H490"/>
            <path d="M607.5 155 V197"/>
            <path d="M607.5 155 V178 H432.5 V197"/>
          </g>
          <path d="M607.5 95 L670 125 L607.5 155 L545 125 Z" fill="#58a6ff0b" stroke="var(--blue)" stroke-width="1.5"/>
          <text x="607.5" y="121" font-size="12" font-weight="600" fill="var(--blue)" data-en="Developer">Développeur</text>
          <text x="607.5" y="136" font-size="11" fill="var(--blue)" data-en="decision">décide</text>
          <rect x="375" y="105" width="115" height="40" rx="4" fill="#f2b84b0b" stroke="var(--amber)"/>
          <text x="432.5" y="130" font-size="14" font-weight="600" fill="var(--amber)" data-en="Revise">Réviser</text>
          <path d="M432.5 105 V70" fill="none" stroke="var(--amber)" stroke-width="1.5" stroke-dasharray="4 3" marker-end="url(#interactive-revise)"/>
          <rect x="375" y="197" width="115" height="40" rx="4" fill="#f08b8b0b" stroke="var(--red)"/>
          <text x="432.5" y="222" font-size="14" font-weight="600" fill="var(--red)" data-en="Stop">Arrêter</text>
          <rect x="550" y="197" width="115" height="40" rx="4" fill="#3ddc970b" stroke="var(--green)"/>
          <text x="607.5" y="222" font-size="14" font-weight="600" fill="var(--green)" data-en="Accept">Accepter</text>
        </svg><small class="annotation" data-en="Interactive by default. The agent can ask for a decision. In rich review, press e to edit a proposed file.">Mode interactif par défaut. L’agent peut demander un arbitrage. En revue enrichie, la touche e permet de modifier un fichier proposé.</small>`,
      note: "Mode interactif par défaut, analyse préalable en lecture seule.",
    },
    {
      title: "On lance un rebase ?",
      layout: "code",
      body:
        pre("$ git ez rebase main") +
        paragraph(
          "On va rejouer le même conflit. La première fois, on examine le diff et on demande une retouche. La seconde, git-ez applique la proposition automatiquement.",
        ),
      note: "Passer au scénario de stock. Inviter le public à repérer ce que la première proposition interactive a oublié.",
    },
  ];
  automaticIntro = [
    {
      title: "Automatiser une intégration",
      layout: "code",
      body: pre(
        "$ git ez rebase upstream/main \\\n    --assume-yes \\\n    --check 'make test'",
      ) + `<p data-en="With --assume-yes, --check runs only after the rebase. If the check fails, the commits remain in place.">Avec --assume-yes, git-ez lance --check uniquement après le rebase. Si le contrôle échoue, les commits restent en place.</p>`,
      note: "Tâches planifiées, CI, tests, rapports. Contrôles d’intégrité maintenus.",
    },
  ];
  technicalSlides = [
    {
      title: "Architecture de git-ez",
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 720 370" role="img" aria-labelledby="arch-title" font-family="system-ui,sans-serif"><title id="arch-title">arch</title><defs><marker id="arch-arrow" viewBox="0 0 8 8" markerWidth="6" markerHeight="6" refX="7" refY="4" orient="auto-start-reverse"><path d="M0 0L8 4L0 8Z" fill="var(--muted)"/></marker><marker id="arch-rev" viewBox="0 0 8 8" markerWidth="6" markerHeight="6" refX="7" refY="4" orient="auto"><path d="M0 0L8 4L0 8Z" fill="var(--amber)"/></marker></defs><rect x="245" y="5" width="230" height="38" rx="5" fill="var(--surface)" stroke="var(--muted)" stroke-width="1.5"/><text x="360.0" y="29.0" font-size="15" fill="var(--muted)" font-weight="600" text-anchor="middle" data-en="Native Git">Git natif</text><path d="M360 47V65" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#arch-arrow)" marker-start="url(#arch-arrow)"/><rect x="55" y="70" width="610" height="82" rx="5" fill="#58a6ff0b" stroke="var(--blue)" stroke-width="1.5"/><text x="360" y="91" font-size="17" fill="var(--blue)" font-weight="600" text-anchor="middle" data-en="git-ez Engine">Moteur git-ez</text><rect x="65" y="105" width="140" height="33" rx="5" fill="#58a6ff12" stroke="#58a6ff33" stroke-width="1.5"/><text x="135" y="126" font-size="12" fill="var(--text)" font-weight="400" text-anchor="middle" data-en="Git lifecycle">Cycle de vie Git</text><rect x="215" y="105" width="140" height="33" rx="5" fill="#58a6ff12" stroke="#58a6ff33" stroke-width="1.5"/><text x="285" y="126" font-size="12" fill="var(--text)" font-weight="400" text-anchor="middle" data-en="State &amp; invariants">État et invariants</text><rect x="365" y="105" width="140" height="33" rx="5" fill="#58a6ff12" stroke="#58a6ff33" stroke-width="1.5"/><text x="435" y="126" font-size="12" fill="var(--text)" font-weight="400" text-anchor="middle" data-en="Validation">Validation</text><rect x="515" y="105" width="140" height="33" rx="5" fill="#58a6ff12" stroke="#58a6ff33" stroke-width="1.5"/><text x="585" y="126" font-size="12" fill="var(--text)" font-weight="400" text-anchor="middle" data-en="Staging &amp; audit">Index et audit</text><path d="M240 152V218" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#arch-arrow)"/><path d="M480 218V152" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#arch-arrow)"/><text x="233" y="169" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="end" data-en="Stop / context">Stop / contexte</text><text x="487" y="210" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="start" data-en="Decision / confidence">Decision / confiance</text><path d="M8 185H712" stroke="var(--neutral)" stroke-dasharray="5 4"/><rect x="8" y="175" width="168" height="21" rx="5" fill="var(--bg)" stroke="var(--line)" stroke-width="1.5"/><text x="92" y="189" font-size="11" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Authority boundary">Frontière d’autorité</text><rect x="115" y="220" width="490" height="58" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="360.0" y="249.0" font-size="15" fill="var(--green)" font-weight="600" text-anchor="middle">Resolver / Genkit</text><text x="360.0" y="267.0" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Investigate · Edit · Execute · Iterate">Investiguer · Éditer · Exécuter · Itérer</text><path d="M240 278V294H185V307" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#arch-arrow)" marker-start="url(#arch-arrow)"/><path d="M480 278V294H535V307" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#arch-arrow)" marker-start="url(#arch-arrow)"/><rect x="55" y="311" width="260" height="52" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="185.0" y="337.0" font-size="15" fill="var(--green)" font-weight="600" text-anchor="middle" data-en="Local tools">Outils locaux</text><text x="185.0" y="355.0" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Filesystem / shell">Fichiers / shell</text><rect x="405" y="311" width="260" height="52" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="535.0" y="337.0" font-size="15" fill="var(--green)" font-weight="600" text-anchor="middle" data-en="LLM provider">Fournisseur LLM</text><text x="535.0" y="355.0" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Inference / tool calls">Inférence / appels d’outils</text></svg><p class="annotation" data-en="Delegate resolution, retain control.">Déléguer la résolution, conserver le contrôle.</p>`,
      note: "Le moteur pilote Git ; le Resolver travaille dans le worktree. Stop transmet le contexte, Decision la justification et la confiance, pas un patch. Les commandes locales sont encadrées, pas isolées par un sandbox.",
    },
    {
      title: "Périmètre d’intervention",
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 720 306" role="img" aria-labelledby="worktree-title" font-family="system-ui,sans-serif"><title id="worktree-title">worktree</title><defs><marker id="worktree-arrow" viewBox="0 0 8 8" markerWidth="6" markerHeight="6" refX="7" refY="4" orient="auto-start-reverse"><path d="M0 0L8 4L0 8Z" fill="var(--muted)"/></marker><marker id="worktree-rev" viewBox="0 0 8 8" markerWidth="6" markerHeight="6" refX="7" refY="4" orient="auto"><path d="M0 0L8 4L0 8Z" fill="var(--amber)"/></marker></defs><rect x="8" y="8" width="530" height="290" rx="5" fill="#161b2255" stroke="var(--neutral)" stroke-width="1.5"/><text x="23" y="32" font-size="16" fill="var(--text)" font-weight="600" text-anchor="start" data-en="Project worktree">Worktree du projet</text><rect x="23" y="44" width="500" height="239" rx="5" fill="#58a6ff09" stroke="var(--blue)" stroke-width="1.5" stroke-dasharray="5 4"/><text x="38" y="67" font-size="15" fill="var(--blue)" font-weight="600" text-anchor="start" data-en="Investigation scope">Périmètre d’investigation</text><rect x="38" y="82" width="143" height="36" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.5"/><text x="109.5" y="105" font-size="13" fill="var(--muted)" font-weight="400" text-anchor="middle" font-family="monospace">README.md</text><rect x="195" y="82" width="143" height="36" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.5"/><text x="266.5" y="105" font-size="13" fill="var(--muted)" font-weight="400" text-anchor="middle" font-family="monospace">docs/</text><rect x="352" y="82" width="143" height="36" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.5"/><text x="423.5" y="105" font-size="13" fill="var(--muted)" font-weight="400" text-anchor="middle" font-family="monospace">config/</text><rect x="38" y="132" width="470" height="136" rx="5" fill="#3ddc9709" stroke="var(--green)" stroke-width="1.5" stroke-dasharray="5 4"/><text x="52" y="154" font-size="14" fill="var(--green)" font-weight="600" text-anchor="start" data-en="Resolution scope — example">Périmètre de résolution — exemple</text><rect x="52" y="166" width="210" height="32" rx="5" fill="var(--surface)" stroke="var(--red)" stroke-width="1.5"/><text x="157" y="187" font-size="13" fill="var(--red)" font-weight="400" text-anchor="middle" font-family="monospace">src/stock.c</text><rect x="276" y="166" width="210" height="32" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="381" y="187" font-size="13" fill="var(--green)" font-weight="400" text-anchor="middle" font-family="monospace">src/stock.h</text><rect x="52" y="205" width="210" height="32" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="157" y="226" font-size="13" fill="var(--green)" font-weight="400" text-anchor="middle" font-family="monospace">src/order.c</text><rect x="276" y="205" width="210" height="32" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="381" y="226" font-size="13" fill="var(--green)" font-weight="400" text-anchor="middle" font-family="monospace">tests/test_stock.c</text><rect x="554" y="8" width="158" height="290" rx="5" fill="var(--surface)" stroke="var(--neutral)" stroke-width="1.5"/><text x="633" y="32" font-size="13" fill="var(--text)" font-weight="600" text-anchor="middle" data-en="Git control plane">État de contrôle Git</text><rect x="565" y="49" width="136" height="32" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.5"/><text x="633" y="70" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="HEAD">HEAD</text><rect x="565" y="93" width="136" height="32" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.5"/><text x="633" y="114" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Index">Index</text><rect x="565" y="137" width="136" height="32" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.5"/><text x="633" y="158" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Refs">Références</text><rect x="565" y="181" width="136" height="32" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.5"/><text x="633" y="202" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Operation state">État opération</text><text x="633" y="269" font-size="12" fill="var(--blue)" font-weight="600" text-anchor="middle" data-en="Engine authority">Autorité du moteur</text></svg><p class="annotation" data-en="Red: conflicted file. Green: supporting edits (example). The worktree is not an OS sandbox.">Rouge : fichier en conflit. Vert : modifications complémentaires (exemple). Le worktree n’est pas un sandbox système.</p>`,
      note: "Le périmètre de résolution est illustratif, pas une liste de fichiers préautorisés. L’agent peut explorer le contexte du projet et modifier des fichiers non conflictuels si nécessaire. L’analyse préalable est en lecture seule.",
    },
    {
      title: "Cycle d’une résolution",
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 720 538" role="img" aria-labelledby="life-title" font-family="system-ui,sans-serif"><title id="life-title">life</title><defs><marker id="life-arrow" viewBox="0 0 8 8" markerWidth="6" markerHeight="6" refX="7" refY="4" orient="auto-start-reverse"><path d="M0 0L8 4L0 8Z" fill="var(--muted)"/></marker><marker id="life-rev" viewBox="0 0 8 8" markerWidth="6" markerHeight="6" refX="7" refY="4" orient="auto"><path d="M0 0L8 4L0 8Z" fill="var(--amber)"/></marker></defs><rect x="245" y="5" width="240" height="56" rx="5" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/><text x="365" y="33" font-size="15" fill="var(--blue)" font-weight="600" text-anchor="middle" data-en="Native Git integration">Intégration Git native</text><text x="365" y="51" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle">Merge / rebase / cherry-pick / revert</text><path d="M365 61V73" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#life-arrow)"/><g transform="translate(0 70)"><path d="M365 7L439 40L365 73L291 40Z" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/><text x="365" y="37" font-size="14" fill="var(--blue)" font-weight="600" text-anchor="middle" data-en="Conflict?">Conflit ?</text><path d="M439 40H527" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#life-arrow)"/><text x="480" y="31" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="No">Non</text><rect x="531" y="16" width="165" height="48" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="613.5" y="36" font-size="15" fill="var(--green)" font-weight="600" text-anchor="middle" data-en="Git completed">Git terminé</text><text x="613.5" y="54" font-size="12" fill="var(--muted)" text-anchor="middle" data-en="Final --check if set">--check final si prévu</text><path d="M365 73V94" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#life-arrow)"/><text x="384" y="88" font-size="11" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Yes">Oui</text><rect x="245" y="98" width="240" height="40" rx="5" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/><text x="365.0" y="123.0" font-size="15" fill="var(--blue)" font-weight="600" text-anchor="middle" data-en="Capture state &amp; context">Capturer état et contexte</text><path d="M365 138V157" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#life-arrow)"/><rect x="245" y="161" width="240" height="58" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="365.0" y="190.0" font-size="15" fill="var(--green)" font-weight="600" text-anchor="middle" data-en="Agentic resolution">Résolution agentique</text><text x="365.0" y="208.0" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Investigate · Edit · Test">Investiguer · Éditer · Tester</text><path d="M365 219V238" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#life-arrow)"/><rect x="245" y="242" width="240" height="48" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="365.0" y="266.0" font-size="15" fill="var(--green)" font-weight="600" text-anchor="middle">finish()</text><text x="365.0" y="284.0" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Rationale &amp; confidence">Justification et confiance</text><path d="M365 290V307" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#life-arrow)"/><path d="M365 309L460 347L365 385L270 347Z" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/><text x="365" y="341" font-size="13" fill="var(--blue)" font-weight="600" text-anchor="middle" data-en="Engine checks">Contrôles moteur</text><text x="365" y="358" font-size="11" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Review or auto">Revue ou auto</text><path d="M270 347H134V190H241" fill="none" stroke="var(--amber)" stroke-width="1.6" marker-end="url(#life-rev)" stroke-dasharray="5 4"/><text x="202" y="337" font-size="12" fill="var(--amber)" font-weight="400" text-anchor="middle" data-en="Revise (interactive)">Réviser (interactif)</text><path d="M460 347H532" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#life-arrow)"/><text x="496" y="337" font-size="11" fill="var(--red)" font-weight="400" text-anchor="middle" data-en="Rejected">Refus</text><rect x="536" y="326" width="160" height="42" rx="5" fill="var(--surface)" stroke="var(--red)" stroke-width="1.5"/><text x="616.0" y="352.0" font-size="15" fill="var(--red)" font-weight="600" text-anchor="middle" data-en="Stop">Arrêt</text><path d="M365 385V409" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#life-arrow)"/><text x="405" y="400" font-size="11" fill="var(--green)" font-weight="400" text-anchor="middle" data-en="Accepted">Accepté</text><rect x="245" y="413" width="240" height="50" rx="5" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/><text x="365.0" y="438.0" font-size="15" fill="var(--blue)" font-weight="600" text-anchor="middle" data-en="Staging &amp; continuation">Index et continuation</text><text x="365.0" y="456.0" font-size="12" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Engine verifies the index">Le moteur vérifie l’index</text><path d="M245 438H10V40H287" fill="none" stroke="var(--muted)" stroke-width="1.6" marker-end="url(#life-arrow)"/><text x="126" y="455" font-size="11" fill="var(--muted)" font-weight="400" text-anchor="middle" data-en="Next conflict / completion">Conflit suivant / fin</text></g></svg>`,
      note: "La boucle représente une intégration merge/rebase/cherry-pick/revert pilotée par le moteur. Sans conflit, une fusion automatique peut néanmoins introduire une régression sémantique. Le seuil de confiance bloque uniquement l’acceptation automatique.",
    },
    {
      title: "Contrôles et limites",
      layout: "diagram",
      body: `<div class="grid">
        <div><b style="color:var(--blue)" data-en="Interactive review">Revue interactive</b>
          <p data-en="If set, --check runs before review. A failure can trigger a revision.">Avec --check, la validation précède la revue. Un échec peut déclencher une révision.</p>
          <p data-en="Below the confidence threshold, you can still approve the proposal.">Sous le seuil de confiance, vous pouvez encore accepter la proposition.</p>
        </div>
        <div><b style="color:var(--green)">--assume-yes</b>
          <p data-en="A request for a human decision or low confidence stops assistance.">Une demande d’arbitrage ou une confiance sous le seuil interrompt l’assistance.</p>
          <p data-en="If set, --check runs only after Git completes integration.">Si vous précisez --check, la validation a lieu uniquement après l’intégration Git.</p>
        </div>
      </div>
      <p data-en="In both modes the engine checks the proposal, HEAD, references, operation state and index.">Dans les deux modes, le moteur vérifie la proposition, HEAD, les références, l’état de l’opération et l’index.</p>
      <p class="annotation" data-en="Passing checks cannot guarantee semantic correctness.">La réussite des contrôles ne garantit pas la correction fonctionnelle.</p>`,
      note: "Les invariants sont vérifiés par le moteur. La confiance du modèle n’est pas une probabilité calibrée. Les tests qualifient les comportements couverts, pas toutes les intentions.",
    },
    {
      title: "Que journalise git-ez ?",
      layout: "diagram",
      body: `<svg class="audit-map" viewBox="0 0 1000 366" role="img" aria-labelledby="audit-title">
        <title id="audit-title" data-en="Conflict 1 in inventory.c. Both rules survive the resolution. git-ez verifies the index, then the rebase advances.">Conflit 1 dans inventory.c. La résolution conserve les deux règles. git-ez vérifie l’index puis le rebase avance.</title>
        <g fill="var(--muted)" font-size="15" font-weight="600" letter-spacing="1.5">
          <text x="12" y="23" data-en="01  /  CONFLICT">01  /  CONFLIT</text>
          <text x="358" y="23" data-en="02  /  SELECTED RESOLUTION">02  /  SOLUTION RETENUE</text>
          <text x="777" y="23" data-en="03  /  GIT OUTCOME">03  /  RÉSULTAT GIT</text>
        </g>
        <g fill="none" stroke-width="3">
          <path stroke="var(--blue)" d="M25 92H259C304 92 281 146 328 146"/>
          <path stroke="var(--amber)" d="M25 200H259C304 200 281 146 328 146"/>
          <path stroke="var(--green)" d="M328 146H360M690 146H746Q768 146 768 124V92H785M785 92V200"/>
        </g>
        <g fill="var(--bg)" stroke-width="4">
          <circle cx="23" cy="92" r="8" stroke="var(--blue)"/>
          <circle cx="23" cy="200" r="8" stroke="var(--amber)"/>
          <circle cx="328" cy="146" r="8" stroke="var(--green)"/>
          <circle cx="785" cy="92" r="8" stroke="var(--green)"/>
          <circle cx="785" cy="200" r="8" stroke="var(--green)"/>
        </g>
        <g font-family="var(--mono)" font-size="18">
          <text x="12" y="72" fill="var(--blue)">HEAD</text>
          <text x="12" y="180" fill="var(--amber)">538c3e5</text>
          <text x="807" y="98" fill="var(--green)">staged</text>
          <text x="807" y="206" fill="var(--green)">advanced</text>
        </g>
        <g fill="var(--text)" font-size="18">
          <text x="12" y="125" data-en="Subtract held stock">Déduire le stock réservé</text>
          <text x="12" y="233" data-en="Enforce the minimum">Respecter le minimum</text>
          <text x="807" y="125" data-en="Index verified">Index vérifié</text>
          <text x="807" y="233" data-en="Rebase advanced">Rebase poursuivi</text>
        </g>
        <rect x="358" y="48" width="334" height="196" rx="10" fill="var(--surface)" stroke="var(--green)" stroke-width="2"/>
        <path d="M359 100H691M359 191H691" stroke="var(--line)"/>
        <text x="381" y="81" font-family="var(--mono)" font-size="21" fill="var(--text)">#1  inventory.c</text>
        <g font-size="18" font-family="var(--mono)">
          <text x="381" y="136" fill="var(--blue)">stock - held</text>
          <text x="381" y="170" fill="var(--amber)">requested &gt;= minimum</text>
        </g>
        <text x="381" y="224" fill="var(--muted)" font-size="17" data-en="Model confidence">Confiance du modèle</text>
        <text x="668" y="225" text-anchor="end" fill="var(--green)" font-size="22" font-weight="600">94 %</text>
        <g stroke="var(--neutral)" fill="none" stroke-dasharray="4 5" stroke-width="1.5">
          <path d="M136 250V279M525 244V279M878 250V279"/>
        </g>
        <rect x="1" y="279" width="998" height="84" rx="8" fill="var(--surface)" stroke="var(--line)"/>
        <path d="M313 295V347M720 295V347" stroke="var(--line)"/>
        <g text-anchor="middle" fill="var(--text)" font-size="17">
          <g font-family="var(--mono)" fill="var(--blue)">
            <text x="157" y="312">conflicts/conflict-0001.diff</text>
            <text x="517" y="312">evidence.audit</text>
            <text x="860" y="312">report.json</text>
          </g>
          <text x="157" y="340" data-en="Conflict → resolution">Conflit → résolution</text>
          <text x="517" y="340" data-en="Tool calls, rationale and decision">Outils, justification et décision</text>
          <text x="860" y="340" data-en="Run summary">Bilan de l’exécution</text>
        </g>
      </svg>
      <p class="annotation" data-en="The report records the Git outcome, even without assistance. The assistance journal distinguishes staging from rebase progress.">Le rapport indique le résultat Git, même sans assistance. Le journal d’assistance distingue l’indexation de la progression du rebase.</p>`,
      note: "Le rapport local report.json existe aussi sans assistance. Pour chaque conflit assisté, suivre le fichier à cet arrêt dans run.json. Ici, advanced indique la progression du rebase. Pour un merge, integrated indique un commit observé. Si le diff initial ne couvre pas tous les blocs, conflicts/selected-0001.diff complète la trace. Les copies complètes restent disponibles pendant la revue. Après vérification, git-ez peut remplacer les copies par des diffs. À la fin de l’arrêt, run.json indique où retrouver la session dans sessions.jsonl et la proposition dans proposals.jsonl. La session renvoie aux actions dans events.jsonl. Tous les arrêts partagent ces journaux. À la fin de l’exécution, evidence.audit regroupe le manifeste, les journaux et les diffs. On peut consulter un conflit sans extraire le ZIP. Le rapport reste accessible séparément. Le journal peut contenir des données sensibles.",
    },
    {
      title: "Choix du modèle",
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 760 340" role="img" aria-labelledby="model27-title" font-family="system-ui,sans-serif"><title id="model27-title" data-en="Model provider adapters">Adaptateurs de modèles</title><defs><marker id="model27-arrow" viewBox="0 0 8 8" markerWidth="6" markerHeight="6" refX="7" refY="4" orient="auto"><path d="M0 0L8 4L0 8Z" fill="var(--muted)"/></marker></defs><rect x="270" y="4" width="220" height="36" rx="5" fill="var(--surface)" stroke="var(--neutral)"/><text x="380" y="19" text-anchor="middle" font-size="14" fill="var(--text)" font-weight="600">git-ez / Genkit</text><text x="380" y="32" text-anchor="middle" font-size="10" fill="var(--muted)" data-en="Provider adapter">Adaptateur de modèle</text><path d="M380 40V51H225V62" fill="none" stroke="var(--muted)" stroke-width="1.3" marker-end="url(#model27-arrow)"/><path d="M380 51H605V62" fill="none" stroke="var(--muted)" stroke-width="1.3" marker-end="url(#model27-arrow)"/><rect x="8" y="64" width="434" height="47" rx="5" fill="var(--surface)" stroke="var(--blue)"/><text x="225" y="82" text-anchor="middle" font-size="15" fill="var(--blue)" font-weight="600">OpenAI-compatible</text><text x="225" y="100" text-anchor="middle" font-size="12" fill="var(--text)" font-family="monospace">/v1/chat/completions</text><rect x="458" y="64" width="294" height="47" rx="5" fill="var(--surface)" stroke="var(--green)"/><text x="605" y="82" text-anchor="middle" font-size="15" fill="var(--green)" font-weight="600" data-en="Native Ollama">Ollama natif</text><text x="605" y="100" text-anchor="middle" font-size="12" fill="var(--text)" font-family="monospace">/api/chat</text><path d="M225 111V122H62V132" fill="none" stroke="var(--muted)" stroke-width="1.3"/><path d="M170 122V132" fill="none" stroke="var(--muted)" stroke-width="1.3"/><path d="M278 122V132" fill="none" stroke="var(--muted)" stroke-width="1.3"/><path d="M225 122H386V132" fill="none" stroke="var(--muted)" stroke-width="1.3"/><path d="M605 111V122H532V132" fill="none" stroke="var(--muted)" stroke-width="1.3"/><path d="M605 122H678V132" fill="none" stroke="var(--muted)" stroke-width="1.3"/><rect x="12" y="132" width="100" height="28" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="62" y="150" text-anchor="middle" font-size="12" fill="var(--text)">OpenAI</text><rect x="120" y="132" width="100" height="28" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="170" y="150" text-anchor="middle" font-size="12" fill="var(--text)">OpenRouter</text><rect x="228" y="132" width="100" height="28" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="278" y="150" text-anchor="middle" font-size="12" fill="var(--text)">vLLM</text><rect x="336" y="132" width="100" height="28" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="386" y="150" text-anchor="middle" font-size="12" fill="var(--text)" data-en="Other APIs">Autres API</text><rect x="462" y="132" width="140" height="28" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="532" y="150" text-anchor="middle" font-size="12" fill="var(--text)">Local</text><rect x="608" y="132" width="140" height="28" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="678" y="150" text-anchor="middle" font-size="12" fill="var(--text)" data-en="Remote">Distant</text><text x="225" y="176" text-anchor="middle" font-size="11" fill="var(--muted)" data-en="Cloud or self-hosted">Cloud ou auto-hébergé</text><text x="605" y="176" text-anchor="middle" font-size="11" fill="var(--muted)" data-en="Self-hosted inference">Inférence auto-hébergée</text><rect x="8" y="188" width="434" height="99" rx="5" fill="var(--surface)" stroke="var(--blue)"/><rect x="458" y="188" width="294" height="99" rx="5" fill="var(--surface)" stroke="var(--green)"/><text x="20" y="208" text-anchor="start" font-size="12" fill="var(--text)" font-family="monospace">git config ez.provider openai</text><text x="20" y="228" text-anchor="start" font-size="12" fill="var(--text)" font-family="monospace">git config ez.model MODEL_ID</text><text x="20" y="248" text-anchor="start" font-size="12" fill="var(--text)" font-family="monospace">git config ez.endpoint URL</text><text x="20" y="268" text-anchor="start" font-size="12" fill="var(--text)" font-family="monospace">git config ez.apiKeyEnv AI_TOKEN</text><text x="468" y="208" text-anchor="start" font-size="11" fill="var(--text)" font-family="monospace">git config ez.provider ollama</text><text x="468" y="228" text-anchor="start" font-size="11" fill="var(--text)" font-family="monospace">git config ez.model qwen3:8b</text><text x="468" y="248" text-anchor="start" font-size="11" fill="var(--text)" font-family="monospace">git config ez.endpoint &#92;</text><text x="468" y="268" text-anchor="start" font-size="11" fill="var(--text)" font-family="monospace">  http://localhost:11434</text><rect x="170" y="300" width="420" height="32" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="265" y="320" text-anchor="middle" font-size="14" fill="var(--green)" font-family="monospace" font-weight="600">git ez probe</text><text x="420" y="320" text-anchor="middle" font-size="12" fill="var(--muted)" data-en="Verify model compatibility">Vérifier la compatibilité</text></svg>`,
      note: "Deux protocoles, pas un catalogue de modèles certifiés. Probe vérifie la compatibilité technique, pas la qualité de résolution. Adapter les capacités de contexte et les options au modèle choisi.",
    },
  ];

  function render() {
    showSlide(0, slides, index);
    $("prev").disabled = index === 0;
  }
  function stepFragment(direction) {
    if (index === 3) {
      const next = Math.max(0, Math.min(3, step + direction));
      if (next === step) return false;
      step = next;
    } else if (index === 7) {
      const next = direction > 0;
      if (next === reveal) return false;
      reveal = next;
    } else {
      return false;
    }
    render();
    return true;
  }
  function go(n, direction = 0) {
    if (n >= slides.length) {
      switchPart(1);
      return;
    }
    index = Math.max(0, n);
    // Forward navigation and direct jumps start unrevealed; backward
    // navigation enters at the final fragment, like a reversible sequence.
    step = direction < 0 && index === 3 ? 3 : 0;
    reveal = direction < 0 && index === 7;
    render();
  }
  controllers[0] = {
    go,
    stepFragment,
    titles: slides.map((slide) => slide.title),
    stop: () => {},
    reset: () => go(0),
  };
}
{
  const root = document.querySelector("#part1");

  const slides = [
    ...experienceIntro,
    {
      title: "Deux règles de stock dans le même conflit",
      layout: "comparison",
      body: `<div class="grid">
        <div><b style="color:var(--blue)">main</b><h2 data-en="Account for reserved stock">Tenir compte du stock réservé</h2>
          <p data-en="12 units in stock, 10 already reserved.">12 unités en stock, dont 10 déjà réservées.</p>
          <div class="stock" aria-hidden="true">${Array.from({length:12}, (_,i) => `<i style="background:var(--${i<10?'neutral':'blue'})"></i>`).join('')}</div>
          <h2 style="margin-top:0.6em"><span style="color:var(--blue)" data-en="2 available units">2 unités disponibles</span></h2>
          <p data-en="Never sell reserved units.">Ne jamais vendre les unités réservées.</p></div>
        <div><b style="color:var(--green)">feature</b><h2 data-en="Enforce a minimum order">Imposer un minimum de commande</h2>
          <p data-en="Example: minimum order of 4 units.">Exemple : minimum de 4 unités.</p>
          <div class="stock" style="width:33.33%" aria-hidden="true">${Array.from({length:4},()=>'<i style="background:var(--green)"></i>').join('')}</div>
          <h2 style="margin-top:0.6em;color:var(--green)" data-en="4 units minimum">4 unités minimum</h2>
          <p data-en="Reject orders below the minimum.">Refuser les commandes sous le minimum.</p></div>
        </div><hr><h2 style="text-align:center;align-self:center" data-en="Both branches modify order validation.">Les deux branches modifient la validation des commandes.</h2>
        <p class="annotation" data-en="3 conflicted files · Recorded demos use a simulated model (demo-fixture).">3 fichiers conflictuels · Démonstrations avec un modèle simulé (demo-fixture).</p>`,
      note: "Expliquer les deux intentions en 30 secondes : main déduit les réservations, feature impose un minimum. Les deux rebases utilisent une fixture, pas un modèle réel.",
    },
    {
      title: "Préserver les deux intentions",
      layout: "data",
      body: `<div style="display:grid;grid-template-columns:minmax(0,1fr) auto minmax(0,1fr);align-items:center;gap:0.6em;text-align:center">
        <div style="border:1px solid var(--line);border-radius:4px;padding:0.65em"><small style="color:var(--blue)">main</small><p style="color:var(--text);margin:0"><span data-en="Quantity ≤ ">Quantité ≤ </span><span style="color:var(--blue)" data-en="available stock">stock disponible</span></p></div>
        <b data-en="AND">ET</b>
        <div style="border:1px solid var(--line);border-radius:4px;padding:0.65em"><small style="color:var(--green)">feature</small><p style="color:var(--text);margin:0"><span data-en="Quantity ≥ ">Quantité ≥ </span><span style="color:var(--green)" data-en="minimum order">minimum de commande</span></p></div>
        </div>
        <table class="demo-results" style="text-align:center">
          <thead><tr><th scope="col" data-en="Order">Commande</th><th scope="col" style="color:var(--blue)" data-en="Available">Disponible</th><th scope="col" style="color:var(--green)">Minimum</th><th scope="col" data-en="Expected">Attendu</th></tr></thead>
          <tbody>
            <tr><th scope="row">4</th><td>2</td><td>—</td><td><strong class="red" data-en="Rejected">Refusée</strong></td></tr>
            <tr><th scope="row">2</th><td>—</td><td>4</td><td><strong class="red" data-en="Rejected">Refusée</strong></td></tr>
            <tr><th scope="row">5</th><td>5</td><td>5</td><td><strong class="green" data-en="Accepted">Acceptée</strong></td></tr>
          </tbody>
        </table><p class="annotation" data-en="Three functional checks demonstrated in the recordings. — : value not needed to explain the rejection.">Trois contrôles fonctionnels montrés dans les enregistrements. — : valeur non nécessaire pour expliquer le refus.</p>`,
      note: "Les deux règles doivent être satisfaites simultanément. Montrer les deux refus et le cas limite accepté avant la démo. Les trois contrôles présentés ne couvrent pas les huit tests du scénario.",
    },
    {
      title: "Rebase interactif",
      layout: "demo",
      cast: 1,
      body: "<p><code>git ez rebase main --ui=rich --check 'sh ./check-inventory.sh'</code><br><span data-en='Demo setting to review the first failure'>Pour examiner le premier échec dans la démo</span> · <code>ez.validationAttempts=1</code></p>",
      note: "Montrer le check en échec, les logs avec l, puis le diff et la demande de révision. Attendre le résultat du nouveau check avant d’accepter. Les trois cas affichés après le rebase illustrent les deux règles.",
    },
    ...automaticIntro,
    {
      title: "Rebase automatique",
      layout: "demo",
      cast: 0,
      body: "<p><code>git ez rebase main --assume-yes</code></p>",
      note: "Montrer le conflit natif, les trois fichiers, la proposition et la reprise de Git. Les trois contrôles finaux donnent 0, 0, 1.",
    },
    {
      title: "Journal d’audit",
      layout: "demo",
      cast: 2,
      body: "<p><code>git ez audit</code> · <kbd>Enter</kbd> <span data-en='Summary'>Résumé</span> · <kbd>i</kbd> <span data-en='Assistance journal'>Journal d’assistance</span> · <kbd>c</kbd> <span data-en='Conflicts'>Conflits</span> · <kbd>d</kbd> Diff · <kbd>t</kbd> <span data-en='Timeline'>Chronologie</span></p>",
      note: "Ouvrir le résumé du rebase automatique avec Entrée. Quitter le pager, puis ouvrir le journal d’assistance avec i sur la même sélection. La touche c ouvre les conflits, d le diff et t la chronologie.",
    },

    {
      title: "Du conflit à la décision",
      layout: "code",
      body: `<pre>git ez audit conflicts
git ez audit conflicts 1 --view diff
git ez audit &lt;run-id&gt; conflicts 1 --view timeline --format=json</pre>
        <div class="grid audit-example">
          <div><h2 data-en="inventory.c · excerpts">inventory.c · extraits</h2>
            <pre>&lt;&lt;&lt;&lt;&lt;&lt;&lt; HEAD
requested &lt;= available(stock, held)
&#61;======
requested &gt;= minimum
&amp;&amp; requested &lt;= available(stock)
&gt;&gt;&gt;&gt;&gt;&gt;&gt; 538c3e5</pre></div>
          <div><h2 data-en="Selected resolution">Solution retenue</h2>
            <pre style="color:var(--green)">return requested &gt; 0
    &amp;&amp; requested &gt;= minimum
    &amp;&amp; requested &lt;= available(stock, held);</pre>
            <p data-en="Subtract held stock and enforce the minimum order. Model confidence · file 94% · proposal 95%.">Déduire le stock réservé et respecter le minimum de commande. Confiance du modèle · fichier 94 % · proposition 95 %.</p></div>
        </div>
        <p class="annotation"><span data-en="Without a run ID, git-ez selects the latest completed run. The number identifies a conflict within that run.">Sans identifiant, git-ez sélectionne la dernière exécution terminée. Le numéro désigne un conflit de cette exécution.</span></p>`,
      note: "Extraits simplifiés du premier conflit de la démo. Le seuil automatique porte sur la proposition. Les scores du modèle ne remplacent pas les tests.",
    },
    {
      title: 'Qui garde réellement le contrôle ?',
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 640 180" role="img" font-family="system-ui,sans-serif"><rect x="210" y="8" width="220" height="50" rx="5" fill="var(--surface)" stroke="var(--neutral)" stroke-width="1.5"/><text x="320" y="38" fill="var(--text)" font-family="monospace" font-size="17" text-anchor="middle">git ez rebase main</text><path d="M320 58V100 M207 132.5H225 M415 132.5H433" fill="none" stroke="var(--neutral)" stroke-width="1.6"/><rect x="17" y="100" width="190" height="65" rx="5" fill="var(--surface)" stroke="var(--muted)" stroke-width="1.5"/><text x="112" y="126" font-size="18" fill="var(--muted)" text-anchor="middle" font-weight="600">Git</text><text x="112" y="148" font-size="12" fill="var(--muted)" text-anchor="middle" data-en="Integration">Intégration</text><rect x="225" y="100" width="190" height="65" rx="5" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/><text x="320" y="126" font-size="18" fill="var(--blue)" text-anchor="middle" font-weight="600">git-ez</text><text x="320" y="148" font-size="12" fill="var(--muted)" text-anchor="middle" data-en="Orchestration">Orchestration</text><rect x="433" y="100" width="190" height="65" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="528" y="126" font-size="18" fill="var(--green)" text-anchor="middle" font-weight="600">LLM</text><text x="528" y="148" font-size="12" fill="var(--muted)" text-anchor="middle" data-en="Resolution">Résolution</text></svg>`,
      note: 'Faire le lien entre le journal d’audit et la séparation des responsabilités.',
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
    const pre = $("terminal");
    if (!pre) return;
    pre.innerHTML = renderCast(events, t, limit, colors);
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
      const recording = typeof casts === "undefined" ? undefined : casts[cast];
      if (!Array.isArray(recording) || recording.length === 0) {
        body.insertAdjacentHTML("beforeend", '<p class="amber" role="alert">Enregistrement indisponible. Vérifiez le chargement de ../assets/casts.js.</p>');
        return;
      }
      events = recording;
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
      title: "Construction du corpus",
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 720 310" role="img" aria-labelledby="build-corpus-title" font-family="system-ui,sans-serif">
        <title id="build-corpus-title" data-en="Synthetic Git histories and expected behavior">Historiques Git synthétiques et comportement attendu</title>
        <text x="16" y="69" fill="var(--green)" font-size="16" font-family="monospace" font-weight="600">main</text>
        <text x="16" y="160" fill="var(--blue)" font-size="16" font-family="monospace" font-weight="600">feature</text>
        <path d="M75 95H435" fill="none" stroke="var(--green)" stroke-width="2"/>
        <path d="M165 95C198 95 205 180 250 180H435" fill="none" stroke="var(--blue)" stroke-width="2"/>
        <g fill="var(--bg)" stroke="var(--green)" stroke-width="2"><circle cx="75" cy="95" r="7"/><circle cx="165" cy="95" r="7"/><circle cx="255" cy="95" r="7"/><circle cx="345" cy="95" r="7"/><circle cx="435" cy="95" r="7"/></g>
        <g fill="var(--bg)" stroke="var(--blue)" stroke-width="2"><circle cx="255" cy="180" r="7"/><circle cx="345" cy="180" r="7"/><circle cx="435" cy="180" r="7"/></g>
        <text x="345" y="68" text-anchor="middle" fill="var(--green)" font-size="18" font-weight="600">Intention A</text>
        <text x="345" y="210" text-anchor="middle" fill="var(--blue)" font-size="18" font-weight="600">Intention B</text>
        <path d="M442 95H536 M442 180C495 180 496 95 536 95" stroke="var(--neutral)" stroke-width="1.8" stroke-dasharray="5 4" fill="none"/>
        <circle cx="548" cy="95" r="12" stroke="var(--amber)" stroke-width="2" fill="var(--bg)"/>
        <text x="548" y="100" text-anchor="middle" fill="var(--amber)" font-size="15" font-weight="600">!</text>
        <text x="548" y="68" text-anchor="middle" fill="var(--amber)" font-size="15" font-weight="600" data-en="Git conflict">Conflit Git</text>
        <path d="M560 95H643" stroke="var(--neutral)" stroke-width="1.8" stroke-dasharray="5 4"/>
        <circle cx="651" cy="95" r="8" fill="var(--bg)" stroke="var(--muted)" stroke-width="2"/>
        <text x="651" y="68" fill="var(--muted)" font-size="14" text-anchor="middle">Merge</text>
        <path d="M651 109V245" stroke="var(--neutral)" stroke-dasharray="4 4" fill="none"/>
        <rect x="100" y="246" width="600" height="58" rx="5" stroke="var(--line)" fill="var(--surface)"/>
        <text x="400" y="268" text-anchor="middle" fill="var(--muted)" font-size="13" data-en="EXPECTED BEHAVIOR">COMPORTEMENT ATTENDU</text>
        <text x="400" y="291" text-anchor="middle" font-size="18" font-weight="600" fill="var(--text)"><tspan fill="var(--green)">Intention A</tspan><tspan> + </tspan><tspan fill="var(--blue)">Intention B</tspan><tspan data-en=" + their interactions"> + leurs interactions</tspan></text>
      </svg><p class="annotation" data-en="Synthetic Git histories · Functional expectations defined before resolution">Historiques Git synthétiques · Attentes fonctionnelles définies avant la résolution</p>`,
      note: "Construire des historiques Git synthétiques et définir les attentes avant la résolution.",
    },
    {
      title: "Composition du corpus",
      layout: "data",
      body: `<svg class="technical-diagram" viewBox="0 0 760 340" role="img" aria-labelledby="corpus-title" font-family="system-ui,sans-serif"><title id="corpus-title" data-en="Corpus composition">Composition du corpus</title>
        <rect x="8" y="4" width="240" height="68" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="128" y="32" text-anchor="middle" font-size="25" font-weight="700" fill="var(--blue)">17</text><text x="128" y="53" text-anchor="middle" font-size="11" fill="var(--muted)" data-en="Scenarios">Scénarios</text>
        <rect x="260" y="4" width="240" height="68" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="380" y="32" text-anchor="middle" font-size="25" font-weight="700" fill="var(--blue)">33</text><text x="380" y="53" text-anchor="middle" font-size="11" fill="var(--muted)" data-en="Merge/rebase cases">Cas merge/rebase</text>
        <rect x="512" y="4" width="240" height="68" rx="5" fill="var(--surface)" stroke="var(--line)"/><text x="632" y="32" text-anchor="middle" font-size="25" font-weight="700" fill="var(--blue)">11</text><text x="632" y="53" text-anchor="middle" font-size="11" fill="var(--muted)" data-en="Language/template families">Familles de langages/templates</text>
        <text x="8" y="98" font-size="15" font-weight="600" fill="var(--text)" data-en="Difficulty levels">Niveaux de difficulté</text><text x="410" y="98" font-size="15" font-weight="600" fill="var(--text)" data-en="Languages &amp; templates">Langages et templates</text>
        <text x="8" y="122" font-size="12" font-weight="600" fill="var(--neutral)" data-en="Level 1">Niveau 1</text><text x="372" y="122" text-anchor="end" font-size="12" fill="var(--text)">2</text><rect x="8" y="128" width="364" height="5" rx="2.5" fill="var(--line)"/><rect x="8" y="128" width="80.89" height="5" rx="2.5" fill="var(--neutral)"/><text x="8" y="148" font-size="11" fill="var(--muted)" data-en="Clean integration &amp; textual overlap">Intégration propre et chevauchements textuels</text>
        <text x="8" y="167" font-size="12" font-weight="600" fill="var(--blue)" data-en="Level 2">Niveau 2</text><text x="372" y="167" text-anchor="end" font-size="12" fill="var(--text)">4</text><rect x="8" y="173" width="364" height="5" rx="2.5" fill="var(--line)"/><rect x="8" y="173" width="161.78" height="5" rx="2.5" fill="var(--blue)"/><text x="8" y="193" font-size="11" fill="var(--muted)" data-en="Behavioral changes &amp; renames">Évolutions fonctionnelles et renommages</text>
        <text x="8" y="212" font-size="12" font-weight="600" fill="var(--amber)" data-en="Level 3">Niveau 3</text><text x="372" y="212" text-anchor="end" font-size="12" fill="var(--text)">9</text><rect x="8" y="218" width="364" height="5" rx="2.5" fill="var(--line)"/><rect x="8" y="218" width="364.00" height="5" rx="2.5" fill="var(--amber)"/><text x="8" y="238" font-size="11" fill="var(--muted)" data-en="API migrations &amp; semantic interactions">Migrations API et interactions sémantiques</text>
        <text x="8" y="257" font-size="12" font-weight="600" fill="var(--red)" data-en="Level 4">Niveau 4</text><text x="372" y="257" text-anchor="end" font-size="12" fill="var(--text)">2</text><rect x="8" y="263" width="364" height="5" rx="2.5" fill="var(--line)"/><rect x="8" y="263" width="80.89" height="5" rx="2.5" fill="var(--red)"/><text x="8" y="283" font-size="11" fill="var(--muted)" data-en="Successive conflicts &amp; complex histories">Conflits successifs et historiques complexes</text>
        <rect x="410" y="110" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="493" y="128" font-size="12" text-anchor="middle" fill="var(--text)">Python</text>
        <rect x="582" y="110" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="665" y="128" font-size="12" text-anchor="middle" fill="var(--text)">C</text>
        <rect x="410" y="142" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="493" y="160" font-size="12" text-anchor="middle" fill="var(--text)">C++17</text>
        <rect x="582" y="142" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="665" y="160" font-size="12" text-anchor="middle" fill="var(--text)">Go</text>
        <rect x="410" y="174" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="493" y="192" font-size="12" text-anchor="middle" fill="var(--text)">Java</text>
        <rect x="582" y="174" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="665" y="192" font-size="12" text-anchor="middle" fill="var(--text)">C#</text>
        <rect x="410" y="206" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="493" y="224" font-size="12" text-anchor="middle" fill="var(--text)">JavaScript</text>
        <rect x="582" y="206" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="665" y="224" font-size="12" text-anchor="middle" fill="var(--text)">TypeScript</text>
        <rect x="410" y="238" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="493" y="256" font-size="12" text-anchor="middle" fill="var(--text)">PHP</text>
        <rect x="582" y="238" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="665" y="256" font-size="12" text-anchor="middle" fill="var(--text)">POSIX Shell</text>
        <rect x="410" y="270" width="166" height="27" rx="4" fill="var(--surface)" stroke="var(--line)"/><text x="493" y="288" font-size="12" text-anchor="middle" fill="var(--text)">HTML / Jinja2</text>
        <path d="M8 309H752" stroke="var(--line)"/><text x="190" y="330" text-anchor="middle" font-size="12" fill="var(--amber)" data-en="31 expected-conflict cases">31 cas avec conflit attendu</text><text x="570" y="330" text-anchor="middle" font-size="12" fill="var(--green)" data-en="2 clean integration controls">2 contrôles sans conflit</text></svg>`,
      note: "Corpus synthétique, difficultés 1 à 4.",
    },
    {
      title: "Séparer résolution et évaluation",
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 720 350" role="img" aria-labelledby="bench30-title" font-family="system-ui,sans-serif" text-anchor="middle"><title id="bench30-title" data-en="Separating resolution and evaluation">Séparer résolution et évaluation</title><defs><marker id="bench30-arrow" viewBox="0 0 8 8" markerWidth="6" markerHeight="6" refX="7" refY="4" orient="auto-start-reverse"><path d="M0 0L8 4L0 8Z" fill="var(--muted)"/></marker></defs>
        <rect x="20" y="12" width="280" height="58" rx="5" fill="var(--surface)" stroke="var(--muted)" stroke-width="1.5"/>
        <text x="160" y="35" font-size="14" fill="var(--text)" font-weight="600" data-en="Prepared Git repository">Dépôt Git préparé</text>
        <text x="160" y="52" font-size="11" fill="var(--muted)" data-en="Fresh, reproducible Git history">Historique neuf et reproductible</text>
        <rect x="474" y="12" width="226" height="58" rx="5" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/>
        <text x="587" y="29" font-size="12" fill="var(--blue)" font-weight="600" data-en="Hidden behavioral tests">Tests fonctionnels cachés</text>
        <text x="587" y="45" font-size="11" fill="var(--text)" data-en="Predefined functional expectations">Attentes fonctionnelles prédéfinies</text>
        <text x="587" y="59" font-size="10" fill="var(--muted)" data-en="Read-only mount">Montage en lecture seule</text>
        <path d="M160 70V105" fill="none" stroke="var(--muted)" stroke-width="1.5" marker-end="url(#bench30-arrow)"/>
        <rect x="20" y="106" width="280" height="144" rx="5" fill="#3ddc9708" stroke="var(--green)" stroke-width="1.5" stroke-dasharray="5 3"/>
        <text x="160" y="128" font-size="14" fill="var(--green)" font-weight="600" data-en="Resolution container">Conteneur de résolution</text>
        <rect x="35" y="148" width="110" height="62" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/>
        <text x="90" y="172" font-size="12" fill="var(--text)" font-weight="600">git-ez</text>
        <text x="90" y="189" font-size="10" fill="var(--muted)">Merge / rebase</text>
        <rect x="172" y="148" width="113" height="62" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/>
        <text x="228.5" y="172" font-size="12" fill="var(--text)" data-en="Repository">Dépôt</text>
        <text x="228.5" y="189" font-size="10" fill="var(--muted)" data-en="Read / write">Lecture / écriture</text>
        <path d="M145 179H172" fill="none" stroke="var(--green)" stroke-width="1.5" marker-end="url(#bench30-arrow)" marker-start="url(#bench30-arrow)"/>
        <text x="160" y="237" font-size="11" fill="var(--muted)" data-en="No hidden tests or reference solutions">Sans tests cachés ni solutions de référence</text>
        <rect x="20" y="280" width="137" height="56" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/>
        <text x="88.5" y="301" font-size="12" fill="var(--text)" data-en="LLM provider">Fournisseur LLM</text>
        <text x="88.5" y="318" font-size="10" fill="var(--muted)" data-en="Real inference">Inférence réelle</text>
        <path d="M88 280V250" fill="none" stroke="var(--muted)" stroke-width="1.5" marker-end="url(#bench30-arrow)" marker-start="url(#bench30-arrow)"/>
        <rect x="168" y="280" width="132" height="56" rx="5" fill="var(--surface)" stroke="var(--muted)" stroke-width="1.5"/>
        <text x="234" y="301" font-size="12" fill="var(--text)" data-en="Result repository">Dépôt résultant</text>
        <text x="234" y="318" font-size="10" fill="var(--muted)" data-en="Preserved evidence">Preuve conservée</text>
        <path d="M234 250V280" fill="none" stroke="var(--muted)" stroke-width="1.5" marker-end="url(#bench30-arrow)"/>
        <path d="M356 99V263" fill="none" stroke="var(--neutral)" stroke-width="1.5" stroke-dasharray="5 4"/>
        <rect x="413" y="106" width="287" height="144" rx="5" fill="#58a6ff09" stroke="var(--blue)" stroke-width="1.5" stroke-dasharray="5 3"/>
        <text x="556.5" y="128" font-size="14" fill="var(--blue)" font-weight="600" data-en="Evaluation container">Conteneur d’évaluation</text>
        <rect x="430" y="148" width="118" height="62" rx="5" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/>
        <text x="489" y="170" font-size="12" fill="var(--text)" data-en="Repository copy">Copie du dépôt</text>
        <text x="489" y="187" font-size="10" fill="var(--muted)" data-en="Disposable">Jetable</text>
        <rect x="566" y="148" width="119" height="62" rx="5" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/>
        <text x="625.5" y="164" font-size="12" fill="var(--text)" data-en="Git checks">Contrôles Git</text>
        <text x="625.5" y="180" font-size="12" fill="var(--text)" data-en="Validity checks">Validité</text>
        <text x="625.5" y="196" font-size="12" fill="var(--text)" data-en="Functional tests">Tests fonctionnels</text>
        <path d="M548 179H566" fill="none" stroke="var(--muted)" stroke-width="1.5" marker-end="url(#bench30-arrow)"/>
        <path d="M587 70V91H625.5V148" fill="none" stroke="var(--blue)" stroke-width="1.5" marker-end="url(#bench30-arrow)"/>
        <text x="556.5" y="237" font-size="11" fill="var(--muted)" data-en="No network · No provider credentials">Sans réseau ni identifiants fournisseur</text>
        <path d="M300 308H390V179H430" fill="none" stroke="var(--muted)" stroke-width="1.5" marker-end="url(#bench30-arrow)"/>
        <text x="345" y="296" font-size="10" fill="var(--muted)" data-en="Copy after">Copie après</text>
        <text x="345" y="322" font-size="10" fill="var(--muted)" data-en="resolution">résolution</text>
        <rect x="445" y="280" width="225" height="56" rx="5" fill="var(--surface)" stroke="var(--blue)" stroke-width="1.5"/>
        <text x="557.5" y="301" font-size="12" fill="var(--text)" font-weight="600" data-en="Evaluation report">Rapport d’évaluation</text>
        <text x="557.5" y="319" font-size="10" fill="var(--muted)" data-en="Git · Functional results · JSON / HTML">Git · Résultats fonctionnels · JSON / HTML</text>
        <path d="M557 250V280" fill="none" stroke="var(--muted)" stroke-width="1.5" marker-end="url(#bench30-arrow)"/>
        </svg><p class="annotation" data-en="Evaluation results never feed back into model resolution.">Les résultats de l’évaluation ne sont jamais renvoyés au modèle.</p>`,
      note: "Les références et tests cachés ne sont pas montés pendant la résolution. Les fixtures publiques peuvent néanmoins être connues du modèle.",
    },
    {
      title: "Peut-on faire confiance à nos tests ?",
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 720 320" role="img" font-family="system-ui,sans-serif" text-anchor="middle"><defs><marker id="qualification32-arrow" markerWidth="7" markerHeight="7" refX="6" refY="3" orient="auto"><path d="M0 0L6 3L0 6Z" fill="var(--neutral)"/></marker></defs><rect x="235" y="5" width="250" height="42" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="360" y="31" font-size="15" fill="var(--text)" font-weight="600" data-en="Prepared scenarios">Scénarios préparés</text><path d="M360 47V60H180V78" fill="none" stroke="var(--neutral)" stroke-width="1.5" marker-end="url(#qualification32-arrow)"/><path d="M360 60H540V78" fill="none" stroke="var(--neutral)" stroke-width="1.5" marker-end="url(#qualification32-arrow)"/><rect x="15" y="79" width="330" height="90" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="180" y="109" font-size="26" fill="var(--text)" font-weight="600">33</text><text x="180" y="134" font-size="15" fill="var(--text)" data-en="Known-correct integrations">Intégrations correctes connues</text><text x="180" y="152" font-size="12" fill="var(--muted)" data-en="Preserve both intentions">Préservent les deux intentions</text><path d="M180 169V187" fill="none" stroke="var(--neutral)" stroke-width="1.5" marker-end="url(#qualification32-arrow)"/><rect x="15" y="188" width="330" height="55" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="180" y="209" font-size="15" fill="var(--text)" font-weight="600" data-en="Must pass">Doivent réussir</text><text x="180" y="228" font-size="12" fill="var(--muted)" data-en="All mandatory checks">Tous les contrôles obligatoires</text><rect x="375" y="79" width="330" height="90" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="540" y="109" font-size="26" fill="var(--text)" font-weight="600">86</text><text x="540" y="134" font-size="15" fill="var(--text)" data-en="Known-incorrect integrations">Intégrations incorrectes connues</text><text x="540" y="152" font-size="12" fill="var(--muted)" data-en="Native sides or targeted semantic errors">Choix d’un côté ou erreurs ciblées</text><path d="M540 169V187" fill="none" stroke="var(--neutral)" stroke-width="1.5" marker-end="url(#qualification32-arrow)"/><rect x="375" y="188" width="330" height="55" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="540" y="209" font-size="15" fill="var(--text)" font-weight="600" data-en="Must fail">Doivent échouer</text><text x="540" y="228" font-size="12" fill="var(--muted)" data-en="Detected by functional checks">Détectées par les tests fonctionnels</text><path d="M180 243V258H540V243" fill="none" stroke="var(--neutral)" stroke-width="1.5"/><path d="M360 258V273" fill="none" stroke="var(--neutral)" stroke-width="1.5" marker-end="url(#qualification32-arrow)"/><rect x="180" y="274" width="360" height="42" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.3"/><text x="360" y="301" font-size="18" fill="var(--green)" font-weight="600" data-en="119 controls successfully qualified">119 contrôles qualifiés avec succès</text></svg><p class="annotation" data-en="No git-ez. No LLM. Deterministic qualification.">Sans git-ez ni LLM. Qualification déterministe.</p>`,
      note: "Qualification documentée du corpus, distincte des résultats des modèles.",
    },
    {
      title: "Même expérience, différents modèles",
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 720 300" role="img" font-family="system-ui,sans-serif" text-anchor="middle"><defs><marker id="experiment33-arrow" markerWidth="7" markerHeight="7" refX="6" refY="3" orient="auto"><path d="M0 0L6 3L0 6Z" fill="var(--neutral)"/></marker></defs><rect x="10" y="5" width="700" height="90" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="360" y="25" font-size="12" fill="var(--muted)" font-weight="600" data-en="CONTROLLED PARAMETERS · 5 DECEMBER 2026">PARAMÈTRES CONTRÔLÉS · 5 DÉCEMBRE 2026</text><rect x="20" y="36" width="161" height="48" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="100.5" y="55" font-size="13" fill="var(--text)" font-weight="600" data-en="Corpus">Corpus</text><text x="100.5" y="72" font-size="11" fill="var(--muted)" data-en="33 integration cases">33 cas d’intégration</text><rect x="193" y="36" width="161" height="48" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="273.5" y="55" font-size="13" fill="var(--text)" font-weight="600" data-en="git-ez">git-ez</text><text x="273.5" y="72" font-size="11" fill="var(--muted)" data-en="v0.1.0-alpha.3">v0.1.0-alpha.3</text><rect x="366" y="36" width="161" height="48" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="446.5" y="55" font-size="13" fill="var(--text)" font-weight="600" data-en="Environment">Environnement</text><text x="446.5" y="72" font-size="11" fill="var(--muted)" data-en="Same toolchains">Mêmes toolchains</text><rect x="539" y="36" width="161" height="48" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="619.5" y="55" font-size="13" fill="var(--text)" font-weight="600" data-en="Evaluation">Évaluation</text><text x="619.5" y="72" font-size="11" fill="var(--muted)" data-en="Same hidden tests">Mêmes tests cachés</text><path d="M360 95V116H120V135" fill="none" stroke="var(--neutral)" stroke-width="1.5" marker-end="url(#experiment33-arrow)"/><path d="M360 116V135" fill="none" stroke="var(--neutral)" stroke-width="1.5" marker-end="url(#experiment33-arrow)"/><path d="M360 116H600V135" fill="none" stroke="var(--neutral)" stroke-width="1.5" marker-end="url(#experiment33-arrow)"/><rect x="10" y="136" width="220" height="76" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="120" y="163" font-size="15" fill="var(--blue)" font-weight="600">GPT-6.1 Sol</text><text x="120" y="190" font-size="20" fill="var(--text)" data-en="33 runs">33 exécutions</text><path d="M120 212V235H360" fill="none" stroke="var(--neutral)" stroke-width="1.5"/><rect x="250" y="136" width="220" height="76" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="360" y="163" font-size="15" fill="var(--blue)" font-weight="600">Qwen 3.8 27B</text><text x="360" y="190" font-size="20" fill="var(--text)" data-en="33 runs">33 exécutions</text><path d="M360 212V235H360" fill="none" stroke="var(--neutral)" stroke-width="1.5"/><rect x="490" y="136" width="220" height="76" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="600" y="163" font-size="15" fill="var(--blue)" font-weight="600">Gemini 3.8 Flash</text><text x="600" y="190" font-size="20" fill="var(--text)" data-en="33 runs">33 exécutions</text><path d="M600 212V235H360" fill="none" stroke="var(--neutral)" stroke-width="1.5"/><path d="M360 235V251" fill="none" stroke="var(--neutral)" stroke-width="1.5" marker-end="url(#experiment33-arrow)"/><rect x="180" y="252" width="360" height="44" rx="5" fill="var(--surface)" stroke="var(--line)" stroke-width="1.3"/><text x="360" y="280" font-size="20" fill="var(--text)" font-weight="600" data-en="99 independent executions">99 exécutions indépendantes</text></svg><p class="annotation" data-en="OpenRouter · Temperature 0 · Context 32,768 · Max output 4,096 · One run per case and model">OpenRouter · Température 0 · Contexte 32 768 · Sortie max. 4 096 · Une exécution par cas et modèle</p>`,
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
      title: "Temps d’exécution et consommation de tokens",
      layout: "data",
      body: `<div class='grid'><div><b>Durée médiane des succès</b><p>GPT · 25.37 s</p>
        <div class='bar'><i style='width:46.799483490130974%;background:var(--blue)'></i></div>
        <p>Qwen · 14.77 s</p>
        <div class='bar'><i style='width:27.245895591219334%;background:var(--blue)'></i></div>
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
      title: "Qu’avons-nous appris ?",
      layout: "data",
      body: `<div style="display:grid;gap:0.9em;width:100%;max-width:76ch;margin-inline:auto">
        <section style="display:grid;gap:0.35em">
          <h3 style="color:var(--green);margin:0 0 0.3em" data-en="Observed results">Résultats observés</h3>
          <div style="display:flex;gap:0.7em;align-items:baseline"><span style="color:var(--green)" aria-hidden="true">✓</span><span data-en="Both branch intentions can be preserved through LLM-assisted resolution.">La résolution assistée par LLM peut préserver les intentions des deux branches.</span></div>
          <div style="display:flex;gap:0.7em;align-items:baseline"><span style="color:var(--green)" aria-hidden="true">✓</span><span data-en="Successful integrations across multiple languages and conflict patterns.">Des intégrations réussies sur plusieurs langages et types de conflits.</span></div>
          <div style="display:flex;gap:0.7em;align-items:baseline"><span style="color:var(--green)" aria-hidden="true">✓</span><span data-en="Different models can achieve comparable functional results.">Différents modèles peuvent obtenir des résultats fonctionnels comparables.</span></div>
        </section>
        <section style="display:grid;gap:0.35em;border-top:1px solid var(--line);padding-top:0.85em">
          <h3 style="color:var(--amber);margin:0 0 0.3em" data-en="Limits of the experiment">Limites de l’expérience</h3>
          <div style="display:flex;gap:0.7em;align-items:baseline"><span style="color:var(--muted)" aria-hidden="true">•</span><span data-en="Small, synthetic corpus — not representative of real-world repositories.">Corpus réduit et synthétique — non représentatif des dépôts réels.</span></div>
          <div style="display:flex;gap:0.7em;align-items:baseline"><span style="color:var(--muted)" aria-hidden="true">•</span><span data-en="Limited repetitions — model consistency remains unmeasured.">Peu de répétitions — la constance des modèles reste à mesurer.</span></div>
          <div style="display:flex;gap:0.7em;align-items:baseline"><span style="color:var(--muted)" aria-hidden="true">•</span><span data-en="Passing functional tests does not establish semantic correctness in every case.">La réussite des tests fonctionnels ne garantit pas la correction sémantique dans tous les cas.</span></div>
        </section>
        </div>`,
      note: "Source : report.html, campagne du 5 décembre 2026, corpus a8f4248db4a1f0ee7ed2, binaire 1dfc56e75fae96c9a622.",
    },
  ];
  function staticChapter(part, content, previous, next) {
    function go(n) {
      if (n < 0) {
        switchPart(previous, controllers[previous].titles.length - 1);
        return;
      }
      if (n >= content.length) {
        if (next !== null) switchPart(next);
        return;
      }
      showSlide(part, content, n);
      partSections[part].querySelector("[data-next]").disabled = next === null && n === content.length - 1;
    }
    controllers[part] = { go, titles: content.map(slide => slide.title), stop: () => {}, reset: () => go(0) };
  }
  technicalSlides.push(
    {
      title: 'Les deux intentions sont-elles préservées ?',
      layout: "diagram",
      body: `<svg class="technical-diagram" viewBox="0 0 640 180" role="img" font-family="system-ui,sans-serif"><rect x="12" y="40" width="188" height="100" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="106" y="73" font-size="14" fill="var(--text)" text-anchor="middle" font-weight="600" data-en="Git integration">Intégration Git</text><text x="106" y="108" font-size="23" fill="var(--green)" text-anchor="middle" data-en="Completed">Terminée</text><rect x="226" y="40" width="188" height="100" rx="5" fill="var(--surface)" stroke="var(--green)" stroke-width="1.5"/><text x="320" y="73" font-size="14" fill="var(--text)" text-anchor="middle" font-weight="600" data-en="Engine checks">Contrôles du moteur</text><text x="320" y="108" font-size="23" fill="var(--green)" text-anchor="middle" data-en="Passed">Réussis</text><rect x="440" y="40" width="188" height="100" rx="5" fill="var(--surface)" stroke="var(--amber)" stroke-width="1.5"/><text x="534" y="73" font-size="14" fill="var(--text)" text-anchor="middle" font-weight="600" data-en="Intended behavior">Comportement attendu</text><text x="534" y="108" font-size="23" fill="var(--amber)" text-anchor="middle" data-en="Preserved?">Préservé ?</text><path d="M200 90H226 M414 90H440" fill="none" stroke="var(--neutral)" stroke-width="1.6"/></svg><p style="text-align:center" data-en="A valid integration is not necessarily a correct integration.">Une intégration valide n’est pas nécessairement correcte.</p>`,
      note: 'Faire écho au conflit qui compile mais introduit une fuite mémoire. Introduire l’évaluation indépendante.',
    },
  );
  staticChapter(2, technicalSlides, 1, 3);
  staticChapter(3, slides, 2, 4);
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
  controllers[4] = {
    go: (index) => {
      if (index < 0) switchPart(3, controllers[3].titles.length - 1);
      else showSlide(4, slides, 0);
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
  if (event.key === "ArrowRight" || event.key === "ArrowLeft") {
    event.preventDefault();
    navigate(part, index, event.key === "ArrowRight" ? 1 : -1);
  }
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
  ...castChapters,
  "Que journalise git-ez ?": "What is recorded?",
  "Et si Git pouvait demander de l’aide ?": "What if Git could ask for help?",
  "Qui garde réellement le contrôle ?": "Who is actually in control?",
  "Les deux intentions sont-elles préservées ?": "Does it preserve both intentions?",
  "Enregistrement indisponible. Vérifiez le chargement de ../assets/casts.js.": "Recording unavailable. Check that ../assets/casts.js is loaded.",
  "Résolution de conflits Git assistée par un LLM":
    "LLM-assisted Git conflict resolution",
  "Après intégration, les deux règles métier doivent être préservées.":
    "After integration, both business rules must be preserved.",
  "Cas de test": "Test case",
  "Résultat attendu": "Expected outcome",
  "Règle à préserver": "Rule to preserve",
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
  "Comportement attendu": "Expected behavior",
  "Journal d’audit": "Audit journal",
  "Du conflit à la décision": "From conflict to decision",
  "Deux règles de stock dans le même conflit":
    "Two stock rules in one conflict",
  "On lance un rebase ?": "Shall we run a rebase?",
  "On va rejouer le même conflit. La première fois, on examine le diff et on demande une retouche. La seconde, git-ez applique la proposition automatiquement.":
    "We’ll replay the same conflict twice. First, we review the diff and request a revision. Then git-ez applies the proposal automatically.",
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
  "II · Expérimenter": "II · Experience",
  "III · Fonctionnement": "III · Under the hood",
  "IV · Évaluer": "IV · Evaluate",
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
  "Terminal fictif.":
    "Fictional terminal.",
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
  "Ouvrir le résumé du rebase automatique avec Entrée. Quitter le pager, puis ouvrir le journal d’assistance avec i sur la même sélection. La touche c ouvre les conflits, d le diff et t la chronologie.":
    "Open the automatic rebase summary with Enter. Close the pager, then use i to open the assistance journal for the same selection. Use c for conflicts, d for the diff and t for the timeline.",
  "Présenter les trois attentes avant les démonstrations. La fixture montre le parcours utilisateur, pas les performances d’un modèle réel. Ces trois contrôles ne couvrent pas les huit tests du scénario.":
    "Present the three expectations before the demonstrations. The fixture demonstrates the user experience, not real model performance. These three checks do not cover all eight scenario tests.",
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
Object.assign(dictionary, {"Périmètre d’intervention": "Investigation and resolution scope", "Cycle d’une résolution": "Resolution lifecycle", "Contrôles et limites": "Checks and limitations"});
Object.assign(dictionary, {"Peut-on faire confiance à nos tests ?": "Can we trust our tests?", "Même expérience, différents modèles": "Same experiment, different models"});
Object.assign(dictionary, {"Qu’avons-nous appris ?": "What did we learn?"});
Object.assign(dictionary, {"Préserver les deux intentions": "Preserving both intentions"});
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
