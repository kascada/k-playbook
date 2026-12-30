---
title: GitHub über run
---

## GitHub über run

Git-Netzbefehle und `gh` gegen ein Dienst-Repo nur mit `k-playbook github run <dienst> -- …`,
bei Schreibzugriff mit `--write`. Wähle den Dienst nach Ziel-Repo: fürs Arbeitsrepo aus
„GitHub: dieses Repo“ bzw. `github.projectServices`, sonst `k-playbook github show`.
Ohne Dienst oder Zugangsdatei wie bisher.

Wenn `run` fehlschlägt oder Nutzer bzw. Client-Berechtigungen ablehnen: kein nacktes `git`
oder `gh`, kein ungefragter Zugangswechsel. Gib nie einen Token-Wert aus. Lies vor dem ersten
GitHub-Zugriff der Sitzung `k-playbook:/instructions/on-demand/github.md`.
