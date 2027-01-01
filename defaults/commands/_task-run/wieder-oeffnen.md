---
title: Erledigten Task wieder öffnen
description: Modul für /k-task-run, vom Hauptkontext unter der Run-Sperre gelesen, wenn ein in Schritt 2 vorgemerktes Wiederöffnen nach der Neuprüfung noch ansteht — k_playbook_doc_reopen, die Kennzeile „wieder geöffnet“ und Replica-Nachlauf.
---

# Erledigten Task wieder öffnen

Dieses Modul liest der Hauptkontext von `/k-task-run` erst bei „Liste neu prüfen“ in
Schritt 5 unter der Run-Sperre: Der Nutzer hat das Wiederöffnen bejaht und der aktuelle
Zustand wurde nach dem Nehmen, auch nach dem Warten, erneut bewertet. Schritt 2 merkt nur vor.

Vor `k_playbook_doc_reopen` und vor dem anschließenden Anhängen jeweils `check` mit
`LOCK_TOKEN`; nur `held` erlaubt das Schreiben. Bei Verlust gilt `sperre.md`, nichts schreiben.
Rufe `k_playbook_doc_reopen`. Nach dem Wieder-Öffnen gelten der Verweis und die `revision` aus
der Antwort als `TASK_REF` und `REVISION`. Dann mit `k_playbook_doc_append` und
`since_revision: REVISION` die Kennzeile anhängen (vorher gezählt, Revisionskette im Command):

```text
<!-- k-task-run: reopened <TASK_FILE> <now.date> -->
```

Ihre Revision ist das neue `REVISION`. Ab dieser Zeile zählt eine frühere Kennzeile
„ausgeführt“ nicht mehr (5a). Meldet ein Lesen oder Zählen unter dem neuen Verweis direkt
danach `not_found` oder eine ältere Revision, ist das der Replica-Nachlauf aus
`k-playbook:/instructions/on-demand/tasks.md`, kein fremder Schreiber.
