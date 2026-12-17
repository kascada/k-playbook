"use strict";

// Seite "Inventar": das Versionsinventar des Projekts.
//
// Stand und Quellenkonfiguration kommen von /api/inventory, die erzeugte Datei
// gerendert von /api/inventory/file. Der einzige schreibende Weg ist der
// Aktualisieren-Knopf: POST /api/inventory stößt die Erhebung an — dieselbe
// Fachlogik wie `k-playbook inventory`, nichts davon wird hier nachgebaut.
//
// Die Quellenkonfiguration wird nur gezeigt, nicht bearbeitet. Es gibt hier
// kein Formular und keinen Endpunkt, der in sie schreibt.

const elements = {
  statusPill: document.getElementById("status-pill"),
  statusFacts: document.getElementById("status-facts"),
  statusMessage: document.getElementById("status-message"),
  run: document.getElementById("inventory-run"),
  runProgress: document.getElementById("run-progress"),
  runProgressText: document.getElementById("run-progress-text"),
  runCard: document.getElementById("run-card"),
  runPill: document.getElementById("run-pill"),
  runMessage: document.getElementById("run-message"),
  runFacts: document.getElementById("run-facts"),
  runFindings: document.getElementById("run-findings"),
  sourcesPill: document.getElementById("sources-pill"),
  sourcesFacts: document.getElementById("sources-facts"),
  sourcesMessage: document.getElementById("sources-message"),
  filePath: document.getElementById("file-path"),
  fileViewer: document.getElementById("file-viewer"),
  fileMessage: document.getElementById("file-message"),
};

// Muss vor den Ladefunktionen laufen: die blenden Karten ein, und das Menü
// zieht das nur mit, wenn es sie schon beobachtet.
buildBlockNav();
// Das Lebenszeichen dieses Fensters: es hält den Dienst aus dem Leerlauf und
// merkt, wenn er weg ist.
startSession((message) => {
  elements.statusMessage.textContent = message;
  elements.run.disabled = true;
});
elements.run.addEventListener("click", runInventory);
loadInventory();
loadFile();

async function loadInventory() {
  try {
    const response = await fetch("/api/inventory", { cache: "no-store" });
    renderInventory(await response.json());
  } catch {
    elements.statusMessage.textContent = "Stand konnte nicht geladen werden.";
  }
}

async function loadFile() {
  elements.fileViewer.classList.add("empty");
  elements.fileViewer.textContent = "Wird geladen...";
  try {
    const response = await fetch("/api/inventory/file", { cache: "no-store" });
    renderFile(await response.json());
  } catch {
    elements.fileViewer.textContent = "";
    elements.fileMessage.textContent = "Inventardatei konnte nicht geladen werden.";
  }
}

// Der Anstoß. Der Knopf ist gesperrt, solange der Lauf steht, und der Ring
// daneben sagt, dass gearbeitet wird — ein Lauf liest jede Quelle des Projekts
// und kann spürbar dauern.
async function runInventory() {
  setRunning(true, "Erhebung läuft — Quellen werden gelesen, das Ergebnis wird mit dem Bestand verglichen...");
  try {
    const response = await fetch("/api/inventory", { method: "POST" });
    const data = await response.json();
    renderRun(data);
    if (data.available) {
      // Stand und Quellenkonfiguration kommen neu vom Server. Die Antwort des
      // Anstoßes trägt keine `sources`; aus ihr zu zeichnen ließe die Karte
      // „Quellenkonfiguration" leer zurück.
      await Promise.all([loadInventory(), loadFile()]);
    }
  } catch {
    elements.runCard.classList.remove("hidden");
    elements.runPill.className = "pill error";
    elements.runPill.textContent = "Fehlgeschlagen";
    elements.runMessage.textContent = "Die Erhebung konnte nicht angestoßen werden.";
  } finally {
    setRunning(false);
  }
}

function setRunning(running, text = "") {
  elements.run.disabled = running;
  elements.runProgress.classList.toggle("hidden", !running);
  elements.runProgressText.textContent = text;
}

// Stand und Quellenkonfiguration, aus der Antwort von GET /api/inventory.
function renderInventory(data) {
  elements.statusFacts.replaceChildren();
  elements.sourcesFacts.replaceChildren();
  elements.statusMessage.textContent = "";
  elements.sourcesMessage.textContent = "";

  if (!data.available) {
    elements.statusPill.className = "pill muted";
    elements.statusPill.textContent = "Nicht anwendbar";
    elements.statusMessage.textContent = data.message || "Keine Projektkonfiguration gefunden.";
    elements.sourcesPill.className = "pill muted";
    elements.sourcesPill.textContent = "Nicht anwendbar";
    elements.run.disabled = true;
    return;
  }

  renderStatus(data.status || {}, data.displayPath || "");
  if (data.sources) {
    renderSources(data.sources);
  }
  elements.run.disabled = false;
}

function renderStatus(status, displayPath) {
  addFact(elements.statusFacts, "Dokument", displayPath || status.path || "");

  // Ohne bereite Kephalaion-Anbindung weiß niemand, ob das Inventar da ist:
  // ein eigener Zustand, kein „fehlt“ — und kein Rückfall auf die Platte.
  if (status.unavailable) {
    elements.statusPill.className = "pill error";
    elements.statusPill.textContent = "Nicht erreichbar";
    elements.statusMessage.textContent = `Die Collection des Projekts ist nicht erreichbar: ${
      status.message || "Kephalaion ist nicht bereit."
    }\nOhne Kephalaion gibt es kein Inventar; die Anbindung steht in der Projekt-Collection auf der Setup-Seite.`;
    addFact(elements.statusFacts, "Stand", "unbekannt");
    return;
  }

  if (!status.present) {
    elements.statusPill.className = "pill warn";
    elements.statusPill.textContent = "Fehlt";
    addFact(elements.statusFacts, "Stand", "noch nicht erhoben");
    return;
  }

  // Ein Befund zum Bestand — defektes oder unvollständiges Frontmatter — ist
  // sichtbar, kein stilles Nullergebnis. Der nächste Lauf schreibt neu.
  if (status.problem) {
    elements.statusPill.className = "pill error";
    elements.statusPill.textContent = "Befund";
    elements.statusMessage.textContent = `Bestand: ${status.problem}. Der nächste Lauf schreibt das Dokument neu.`;
  } else {
    elements.statusPill.className = "pill ok";
    elements.statusPill.textContent = "Vorhanden";
  }

  addFact(elements.statusFacts, "Zuletzt inhaltlich geändert", status.generatedAt || "unbekannt");
  addFact(elements.statusFacts, "Revision", String(status.revision ?? "unbekannt"));
  addFact(elements.statusFacts, "Erzeuger", status.generatedBy || "unbekannt");
  addFact(elements.statusFacts, "Quellen gelesen", String(status.sourcesRead ?? 0));
  addFact(elements.statusFacts, "Quellen konfiguriert", String(status.sourcesConfigured ?? 0));
  addFact(elements.statusFacts, "Einträge", String(status.entries ?? 0));
  addFact(elements.statusFacts, "Abweichungen", String(status.deviations ?? 0));
  addFact(elements.statusFacts, "Abgelehnte Quellen", String(status.rejected ?? 0));
  addFact(elements.statusFacts, "Nicht durchsuchte Quellen", String(status.sourcesExcluded ?? 0));
  addFact(elements.statusFacts, "Nicht auswertbare Quellen", String(status.sourcesUnevaluable ?? 0));
}

// Die Quellenkonfiguration: Ort, Zustand, Zahlen. Kein Formular. Sie liegt
// als Dokument in der Collection des Projekts (keph:/k-playbook/inventory.md);
// ist Kephalaion nicht erreichbar, ist das ein eigener Zustand, kein „fehlt“.
function renderSources(sources) {
  addFact(elements.sourcesFacts, "Dokument", sources.displayPath || sources.path || "");

  if (sources.state === "unavailable") {
    elements.sourcesPill.className = "pill error";
    elements.sourcesPill.textContent = "Nicht erreichbar";
    elements.sourcesMessage.textContent =
      `${sources.error || "Kephalaion ist nicht erreichbar."}\nEine Erhebung bricht damit ab; es gibt keinen Rückfall auf die Platte.`;
    return;
  }

  if (sources.error) {
    elements.sourcesPill.className = "pill error";
    elements.sourcesPill.textContent = "Defekt";
    elements.sourcesMessage.textContent = `${sources.error}\nEine Erhebung bricht damit ab, bis das Dokument repariert ist.`;
    return;
  }

  if (!sources.present) {
    elements.sourcesPill.className = "pill muted";
    elements.sourcesPill.textContent = "Fehlt";
    elements.sourcesMessage.textContent =
      `Kein Fehler: es gelten die Standardquellen unterhalb der Projektwurzel. /k-doc-inventory legt das Dokument bei der ersten bestätigten Ergänzung an.`;
    return;
  }

  elements.sourcesPill.className = "pill ok";
  elements.sourcesPill.textContent = "Vorhanden";
  elements.sourcesMessage.textContent = "";
  addFact(elements.sourcesFacts, "Zusätzliche Quellen", String(sources.sources ?? 0));
  addFact(elements.sourcesFacts, "Ausschlussmuster", String(sources.exclude ?? 0));
  addFact(elements.sourcesFacts, "Konfigurierte Helm-Werte", String(sources.helmValues ?? 0));
}

// Das Ergebnis eines Anstoßes: Erfolg oder Abbruch, die Zahlen des Laufs, und
// jede Ablehnung, jeder greifende Ausschluss und jeder Hinweis im Wortlaut.
// Eine Ablehnung ist eine Lücke im Inventar; sie hier wegzulassen wäre der
// Fehler.
function renderRun(data) {
  elements.runCard.classList.remove("hidden");
  elements.runFacts.replaceChildren();
  elements.runFindings.replaceChildren();
  elements.runMessage.textContent = "";

  if (!data.available) {
    elements.runPill.className = "pill muted";
    elements.runPill.textContent = "Nicht anwendbar";
    elements.runMessage.textContent = data.message || "Keine Projektkonfiguration gefunden.";
    return;
  }

  if (!data.ok) {
    elements.runPill.className = "pill error";
    elements.runPill.textContent = "Abgebrochen";
    // Ob das Dokument angefasst wurde, sagt allein das Outcome: der Lauf kann
    // an der Anbindung, an der Quellenkonfiguration oder erst beim Schreiben
    // scheitern.
    const written = Boolean(data.outcome && data.outcome.written);
    elements.runMessage.textContent = `${data.message || "Erhebung abgebrochen."}\n${
      written ? "Das Dokument wurde geschrieben." : "Es wurde nichts geschrieben; der bisherige Stand bleibt."
    }`;
    return;
  }

  const outcome = data.outcome || {};
  const summary = data.summary || {};
  const rejected = summary.rejected || 0;
  const unevaluable = summary.unevaluable || 0;

  // Eine nicht auswertbare Quelle ist wie eine Ablehnung eine Lücke im
  // Inventar: sie wurde gelesen, hat aber nichts ergeben.
  elements.runPill.className = rejected > 0 || unevaluable > 0 ? "pill warn" : "pill ok";
  elements.runPill.textContent =
    rejected > 0 ? "Mit Ablehnungen" : unevaluable > 0 ? "Mit nicht auswertbaren Quellen" : "Erfolgreich";
  const revision = outcome.revision ? `, Revision ${outcome.revision}` : "";
  elements.runMessage.textContent = outcome.written
    ? `Geschrieben: ${data.displayPath || outcome.path} (erhoben ${outcome.at || ""}${revision}).`
    : `Unverändert: ${data.displayPath || outcome.path} — die Erhebung ist inhaltlich dieselbe (erhoben ${outcome.at || ""}${revision}).`;
  if (outcome.problem) {
    elements.runMessage.textContent += `\nHinweis zum Bestand: ${outcome.problem}`;
  }
  // Die README des Verzeichnisses kommt aus ihrer Vorlage; scheitert nur sie,
  // ist das Inventar trotzdem geschrieben.
  const readme = data.readme;
  if (readme && readme.status === "failed") {
    elements.runPill.className = "pill warn";
    elements.runMessage.textContent += `\nREADME nicht geschrieben: ${readme.ref} — ${readme.message || readme.code || ""}`;
  } else if (readme && (readme.status === "created" || readme.status === "written")) {
    elements.runMessage.textContent += `\nREADME aus der Vorlage geschrieben: ${readme.ref}.`;
  }

  if (data.rebuildSummary) {
    if (data.rebuild?.warning) elements.runPill.className = "pill warn";
    elements.runMessage.textContent += `\n${data.rebuildSummary}`;
  }

  addFact(elements.runFacts, "Ausgewertete Quellen", String(summary.sources || 0));
  addFact(elements.runFacts, "Konfigurierte Zusatzquellen", String(summary.configuredSources || 0));
  addFact(elements.runFacts, "Einträge", String(summary.entries || 0));
  addFact(elements.runFacts, "Abweichungen", describeDeviations(summary));
  addFact(elements.runFacts, "Abgelehnte Quellen", String(rejected));
  addFact(elements.runFacts, "Nicht durchsuchte Quellen", String(summary.excluded || 0));
  addFact(elements.runFacts, "Nicht auswertbare Quellen", String(unevaluable));
  addFact(elements.runFacts, "Hinweise", String(summary.notes || 0));

  for (const rejection of data.rejections || []) {
    elements.runFindings.append(findingBox("Abgelehnt", describeRejection(rejection), true));
  }
  for (const exclusion of data.exclusions || []) {
    if (!exclusion.skipped) {
      continue;
    }
    elements.runFindings.append(
      findingBox(
        "Nicht durchsucht",
        `${exclusion.pattern} (${exclusion.origin}): ${exclusion.skipped} Quellen übergangen — ${exclusion.reason}`,
        false,
      ),
    );
  }
  for (const source of data.unevaluable || []) {
    elements.runFindings.append(
      findingBox("Nicht auswertbar", `${source.file} (${source.kind}) — der Grund steht unter den Hinweisen`, true),
    );
  }
  for (const note of data.notes || []) {
    elements.runFindings.append(findingBox("Hinweis", note.source ? `${note.source}: ${note.text}` : note.text, false));
  }
}

// Gruppen, nicht Zeilen; die widersprüchlichen daneben, weil sie die Frage
// aufwerfen: dieselbe Umgebung sagt Verschiedenes.
function describeDeviations(summary) {
  const total = summary.deviations || 0;
  const conflicting = summary.conflicting || 0;
  return conflicting > 0 ? `${total} (davon ${conflicting} widersprüchlich)` : String(total);
}

// Angefragter und aufgelöster Pfad, damit erkennbar ist, was tatsächlich
// gelesen worden wäre — dieselbe Form wie in der Ausgabe des Subkommandos.
function describeRejection(rejection) {
  if (!rejection.resolved || rejection.resolved === rejection.requested) {
    return `${rejection.requested}: ${rejection.reason}`;
  }
  return `${rejection.requested} → ${rejection.resolved}: ${rejection.reason}`;
}

function findingBox(kind, text, warning) {
  const box = document.createElement("div");
  box.className = "setting";

  const title = document.createElement("div");
  title.className = warning ? "setting-state warn" : "setting-state";
  title.textContent = kind;
  const body = document.createElement("p");
  body.className = "setting-note";
  body.textContent = text;
  box.append(title, body);
  return box;
}

function renderFile(data) {
  elements.fileMessage.textContent = data.message || "";
  elements.filePath.textContent = data.path || "";

  if (!data.available) {
    elements.fileViewer.textContent = "";
    elements.fileMessage.textContent = "Keine Projektkonfiguration gefunden.";
    return;
  }
  if (!data.present || !data.html) {
    elements.fileViewer.textContent = "";
    return;
  }

  elements.fileViewer.classList.remove("empty");
  // Das HTML kommt aus dem eigenen Backend. Gerendert wird dort mit
  // abgeschaltetem Roh-HTML, es steht also nichts darin, was nicht aus der
  // Markdown-Struktur des Dokuments stammt.
  elements.fileViewer.innerHTML = data.html;
}

// Legt eine Zeile in einer Faktenliste an. Dieselbe Form wie auf der
// Setup-Seite; die Seiten teilen sich kein Skript außer session.js und nav.js.
function addFact(list, term, detail) {
  const row = document.createElement("div");
  const dt = document.createElement("dt");
  dt.textContent = term;
  const dd = document.createElement("dd");
  dd.textContent = detail;
  row.append(dt, dd);
  list.append(row);
  return row;
}
