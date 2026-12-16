# Personal model assignments

This page is the single definition of `models.yaml`. The reader, CLI, MCP tool, health check
and tests refer to this contract.

**Status (2026-12-16, Task 217):** reading, reporting and checking the assignment are in
scope. This file does not configure any client or generate any agents.

## Location

The file is personal, optional, and shared across projects on the machine. A non-empty
`K_PLAYBOOK_MODELS_CONFIG` must be an absolute path. The reader uses an absolute override
verbatim, regardless of the working directory. A relative override is a configuration error:
no path is opened, there is no fallback, and all tiers report `datei-fehlerhaft`. The report
has an empty `file`, `present: false`, and a diagnostic at `K_PLAYBOOK_MODELS_CONFIG`.
Health names the variable and the absolute-path requirement without echoing its value.
If the override is unset or empty, the reader uses `$XDG_CONFIG_HOME/k-playbook/models.yaml`
when `XDG_CONFIG_HOME` is absolute, and `~/.config/k-playbook/models.yaml` otherwise.
No read creates or changes the file.
The reader opens the file without waiting for a FIFO writer, checks that the opened file is
regular, and reads at most 64 KiB (65,536 bytes) plus one byte to detect oversize files.
Symlinks to regular files are supported. Non-regular and oversized files are diagnosed as
`datei-fehlerhaft`; no part of the assignment is used.

## Format

```yaml
enabled: true
assistants:
  claude-code:
    enabled: true
    tiers:
      klein: haiku
      standard: sonnet
      stark: opus
  opencode:
    tiers:
      klein: litellm/klein
      standard: litellm/standard
      stark: litellm/stark
```

The root, `assistants`, each known assistant entry and its `tiers` are mappings whenever
present. The known assistants are `claude-code`, `opencode` and `cursor`; `cursor` is
recognized but not used by a client integration yet. The known tier keys are `klein`,
`standard` and `stark`. k-playbook assigns the agent names `k-klein`, `k-standard` and
`k-stark`; they do not belong in the file.

`enabled` at the root and assistant level defaults to `true`. If present it must be a plain
`true` or `false`, not a quoted string. A known tier value must be a scalar. Its decoded
text is passed through unchanged, in the client's own format, including any slashes. The
reader does not consult the client or its model list and does not interpret LiteLLM aliases.

### Supported YAML subset

The strict `yamllite` reader accepts space-indented block mappings and single-line flow
mappings (`{klein: haiku}`), including empty mappings (`{}`). A flow mapping used as a value
can follow the key on the same line or appear on its own indented line. This also applies
to single-line scalar values. The whole file, including comments, must be valid UTF-8 and
contain only characters allowed literally in YAML. One UTF-8 byte order mark (BOM) at the
very start of the file is ignored. Elsewhere U+FEFF is rejected in syntax, unquoted keys
and values, and comments. Inside a quoted scalar it is preserved as literal text.
Line endings may be LF, CRLF or CR. A blank or comment-only file is an empty root mapping.
Lists in block or single-line flow form are understood, but are not valid in any known field.
Nested block lists may start on the same line as the outer dash (`- - item`). Flow lists allow
a trailing comma, but an empty string item must be quoted. Use single-line plain, single-quoted
or double-quoted scalars. Plain scalars trim surrounding whitespace. An unquoted `#` at the
start of a line, after whitespace, or at the start of a flow token starts a comment; `foo#bar`
remains literal. A comment consumes the rest of the line. If that leaves a single-line
flow collection unclosed, the file is invalid. In block form, embedded brackets and braces
are literal, as in `klein: provider/id[preview]`. Inside a flow mapping or list, quote a scalar
containing brackets, braces or commas so they are not read as collection syntax.
Apostrophes inside plain scalars are literal. Quotes preserve spaces and `#`; single quotes
escape an apostrophe by doubling it. Double quotes use Go's `strconv.Unquote` string escapes;
the decoded text must be valid UTF-8. In a flow mapping, a colon immediately followed by
another plain text character is part of an unquoted key, not the key/value separator.
In both block and flow mappings, `extra:: note` has the key `extra:` and the value `note`.
An explicitly quoted empty key (`''` or `""`) is an unknown key; an omitted key is not
supported. The two quoted forms denote the same key for duplicate checking.
Quote a value ending in a colon, or any name or value that would otherwise be read as syntax.
An omitted or empty tier value warns and counts as missing; an omitted mapping value is not
an empty mapping. Plain scalar text such as `null` is not converted into another type.

One optional starting `---` and one optional closing `...` are allowed. Each must be
unindented and on its own line, with an optional trailing comment. A closing marker requires
a document; `---` followed by `...` is an explicit empty document, but `...` alone is invalid.
The spellings `---` and `...` are ordinary text in keys and values, including inline values
and single-line indented values. Additional documents, anchors,
aliases, merge keys, tags, directives, complex keys, multiline scalars and block
scalar indicators (`|` and `>`) are not supported. They are rejected, not expanded or taken
as literal text. Quoted values such as `'*alias'` are ordinary text.

## Reading and reporting

Unknown keys, assistant names and tier keys warn and are skipped; their contents are parsed
in the supported YAML subset but not checked against the model schema. Duplicate keys in
mappings checked against the schema are errors. These checks also apply when disabled.
Unreadable files, unsupported or malformed YAML and errors in the known structure invalidate
the entire file: no partial assignments are used. A dangling symlink is an unreadable file,
not an absent one.

`k-playbook models show [--json]` and `k_playbook_models` read the same report. It gives the
path, whether the file is present, structured warnings and problems, and the result for
all known assistant/tier pairs. A report remains readable when the file is faulty. Health
lists warnings and errors under `models`; an absent file contributes no entry. Health and
briefing show generic messages with line numbers when available, never configuration keys,
source lines or model values. Use the model report for details.

Each result names the agent and either the model or the first applicable reason below:

| Reason | No model because… |
|---|---|
| `datei-fehlerhaft` | The file or its path could not be read, or the file is invalid. |
| `datei-fehlt` | The optional file is absent. |
| `aus` | The whole assignment is disabled. |
| `assistent-fehlt` | The assistant entry is absent. |
| `assistent-aus` | The assistant's assignment is disabled. |
| `stufe-fehlt` | The tier, its value, or the `tiers` mapping is absent. |

The display says `erbt` for these results: the session model is the check's expectation
for an agent without its own model and without an effective client override. That is not
a guarantee of what the client ran. A match does not prove inheritance.

## Outlook (not part of this contract)

Generating tier agents from this assignment and reusing it for persona agents are separate
steps. The file does not choose where generated agent definitions will live.
