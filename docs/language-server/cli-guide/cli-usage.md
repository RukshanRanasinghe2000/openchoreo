# OpenChoreo linter CLI guide

Use `occ lint` to check OpenChoreo YAML before applying it or submitting a pull
request. It checks resource schemas, references, and supported CEL expressions,
can repair common typos, and can run pre-render and post-render validation.

The linter is part of the `occ` executable. No separate linter or language-server
process is needed. `occ linter` is an alias for `occ lint`; the examples below use
the shorter spelling.

Jump to: [commands](#command-reference), [file/folder scope](#choose-what-to-validate),
[flags](#validation-options), [rendering checks](#pre-render-and-post-render-validation),
[repairs](#repair-common-mistakes),
[output](#read-validation-results), [CI](#exit-codes-and-ci),
[suppressions](#suppress-a-document-diagnostic), or [troubleshooting](#troubleshooting).

## Quick start

From a terminal where `occ` is installed:

```sh
occ login
occ lint vali --detect ./manifests
```

Replace `./manifests` with the directory containing your OpenChoreo YAML.
To validate only one file:

```sh
occ lint vali ./manifests/component.yaml
```

Use `./occ` if the executable is in your current directory, or its absolute path
for a custom build. On Windows, the executable is `occ.exe`. Quote paths containing
spaces, for example `occ lint vali "./my manifests/component.yaml"`.

### Authentication

Validation requires the existing CLI authentication. Run `occ login` first when
security is enabled. The CLI refreshes expired credentials when possible; if it
cannot authenticate, it stops validation and asks you to log in. It does not open
the login flow automatically.

Use `occ login --help` for connection and login options. Existing security-disabled
control planes follow the normal CLI policy. Help and linter version commands
do not require a validation login.

## Command reference

| Command | Purpose |
| --- | --- |
| `occ lint vali <file>` | Validate one file. |
| `occ lint vali --batch <folder>` | Validate YAML directly inside a folder. |
| `occ lint vali --detect <folder>` | Validate YAML in a folder and all subfolders. |
| `occ lint validate ...` | Alias for `occ lint vali ...`, with the same flags. |
| `occ lint version` | Print the linter's `occ` version and selected template version. |
| `occ lint help` | Show the linter overview. |
| `occ lint vali --help` | Show validation options. |

`occ lint --help` and `occ lint -h` also show the overview. `occ lint --version`
and `occ lint -version` also print the linter version.

There is no `occ lint config`, `occ lint render`, or `occ lint completion` command.

## Choose what to validate

### One file

```sh
occ lint vali ./manifests/component.yaml
```

Multi-document YAML files using `---` are supported. Normal validation reads files
from disk; save editor changes before running the CLI.

### A folder without subfolders

```sh
occ lint vali --batch ./manifests
# Short form:
occ lint vali -b ./manifests
```

### A folder and all subfolders

```sh
occ lint vali --detect ./manifests
```

Choose either `--batch` or `--detect`. A directory without one of these flags is
a usage error. Pass one target per invocation; do not pass several files and
expect all of them to be validated.

Folder discovery selects `.yaml` and `.yml` files declaring an OpenChoreo
`apiVersion`, such as `openchoreo.dev/v1alpha1`. Other files are skipped. An empty
scan succeeds, so check your target path if you expected findings. An explicitly
named file without an OpenChoreo API declaration fails validation.

### Reference and dependency scope

| Mode | Resource-name lookup | Referenced parameter/environment-config schemas and runtime validation inputs |
| --- | --- | --- |
| One file | Recursively searches the containing Git repository; outside Git, lookup can extend to the filesystem root. | Uses OpenChoreo YAML directly in the file's directory. |
| `--batch` | YAML directly in the selected directory. | Uses that same directory's selected files. |
| `--detect` | YAML throughout the selected directory tree. | Uses that same tree's selected files. |

A `location-not-found` warning means the name was not found in the local lookup
scope. CLI linting does not receive the VS Code extension's cluster-resource
feeds, so this warning alone does not prove a resource is missing from the cluster.

For resources spread across directories, prefer `--detect` on a common parent that
contains the Component, Workload, ComponentType, Traits, and other dependencies.
The CLI validates the selected tree; it does not automatically limit a broad scan
to the project currently open in VS Code.

## Validation options

Place flags before the path, as shown in the examples.

| Option | Meaning |
| --- | --- |
| `-b`, `--batch` | Scan the folder's top level only. |
| `--detect` | Scan the folder recursively. |
| `--obj` | Write one JSON report to stdout. |
| `--fix` | Repair supported typos and formatting in place, then validate again. |
| `--dry-run` | With `--fix`, preview changes without writing files. |
| `--render` | Enable post-render validation. |
| `--template-version <version>` | Select an available template version for validation and save that selection. |
| `-p N`, `--parallel N` | Set folder-validation workers; default follows Go's available processor parallelism. |
| `-q`, `--quiet` | Hide the folder progress header; findings and summaries remain. |
| `-v`, `--verbose` | Write debug details such as path, worker count, and template selection to stderr. |
| `--no-color` | Use `ERROR`, `WARN`, and `OK` instead of glyph icons. |
| `-h`, `--help` | Show help. |

The legacy spellings `-detect`, `-obj`, `-fix`, `-dry-run`, `-no-color`, and
`-template-version` are also supported. Use `--render` with two dashes.
The `NO_COLOR` environment variable also enables plain text markers.

Examples:

```sh
occ lint vali --detect --parallel 4 ./manifests
occ lint vali --detect --quiet --no-color ./manifests
occ lint vali --detect --verbose ./manifests
```

## Pre-render and post-render validation

Document checks include required fields, types, unknown fields, supported
references, literal value checks, and CEL expression syntax/type checks in
supported template resources.

Pre-render checks validate concrete resource inputs and cross-resource rules
using the definitions available in the selected files. They run by default in
folder validation and single-file text validation.

Add `--render` to render the resource bundle and evaluate its configured
post-render rules:

```sh
occ lint vali --detect --render ./manifests
```

For example, a platform rule can reject a replica count above its allowed maximum
before rendering, or a privileged container after rendering. The actual policies
depend on the resource definitions; these examples are not universal defaults.
Rendering validation checks the generated resources; it does not apply them.

Include the necessary Component, Workload, type, and Trait definitions in the
scan. Missing dependencies can cause rendering errors, such as
`no Workload for Component ... was found in the active directory`.

For a single-file **text** invocation with `--render`, the linter uses OpenChoreo
YAML siblings in the same directory to assemble the rendering bundle. For files
distributed across subfolders, use `--detect` on their common parent instead.

For **JSON reports including runtime checks**, use a folder target:

```sh
occ lint vali --detect --render --obj ./manifests > lint-report.json
```

The current single-file `--obj` path reports document checks but does not run the
folder-level pre-render/post-render passes, even if `--render` is supplied.

## Repair common mistakes

Preview repairs first:

```sh
occ lint vali --fix --dry-run ./manifests/component.yaml
occ lint vali --detect --fix --dry-run ./manifests
```

Apply them after reviewing the proposed diff:

```sh
occ lint vali --fix ./manifests/component.yaml
occ lint vali --detect --fix ./manifests
```

`--fix` can correct unambiguous misspelled field names, resource kinds, and
schema-defined enum values. It also removes trailing whitespace, normalizes CRLF
line endings to LF, collapses repeated blank lines, and normalizes the final
newline while protecting block-scalar content.

For example, `componentTyp` can be corrected to `componentType` when that is the
only suitable schema field. Repairs do not invent missing values, convert every
incorrect data type, or fix rendering policies. Ambiguous candidates and edits
that would overwrite an existing field are left unchanged. Files that cannot be
parsed are reported rather than rewritten.

Writes are atomic and preserve the file's permission mode. Review the resulting
diff before committing. The report normally describes remaining findings after
repairs, and text summaries count files actually rewritten.

`--dry-run` requires `--fix`. It leaves files unchanged and reports their existing
diagnostics, but the document-check exit status reflects the proposed repaired
content. Consequently, a successful preview does not mean the file on disk is
already valid. Bundle-level rendering checks still use files on disk; rerun
validation after applying repairs.

## Read validation results

### Text output

Findings include a location, diagnostic code, and explanation. For example:

```text
ERROR 4:9 [name-invalid] metadata.name "MY_APP" must consist of lowercase ...
```

This example is abbreviated. Line and column numbers are 1-based. Folder reports
include file paths; text summaries report errors, warnings, and rewritten files
when applicable. Folder timing details are written to stderr.

### JSON output

```sh
occ lint vali --detect --obj ./manifests > lint-report.json
```

The report contains `linter_version`, `schema_version`, and `runs`. Each run has
the tool name `occ linter` and a `results` array. Each result can contain:

| Field | Meaning |
| --- | --- |
| `ruleId` | Diagnostic code, for example `unknown-field`. |
| `level` | `error`, `warning`, or `note` for informational/hint findings. |
| `message.text` | Description of the problem. |
| `locations[].physicalLocation.artifactLocation.uri` | Source-file location. |
| `locations[].physicalLocation.region` | 1-based `startLine` and `startColumn`, when available. |

`--obj --fix` also includes `runs[0].fixes` when repairs are proposed or made.
JSON mode aggregates folder findings into one report instead of printing one
report per file. Logs and debug output go to stderr. Failures before validation,
such as authentication or invalid arguments, may produce no JSON report; always
check the exit status too. This JSON structure is SARIF-like; do not assume it is
a complete SARIF document suitable for direct upload to every code-scanning tool.

## Exit codes and CI

| Code | Meaning |
| --- | --- |
| `0` | Validation passed; warnings alone do not fail the run. An empty folder scan also succeeds. |
| `1` | Validation errors, read/parse failures, authentication failures, or runtime failures. |
| `2` | Usage mistake, such as an unknown option, missing path, or unavailable explicit template version. |

Example CI steps, after configuring the intended CLI context and providing login
secrets through the runner:

```sh
occ login --client-credentials
occ lint vali --detect --render --obj ./manifests > lint-report.json
```

Let the validation command's nonzero status fail the job and upload the JSON report
even when validation fails. For shell steps with several commands, use the CI
runner's fail-on-error behavior. Do not add `|| true` if linting should gate the
change. Use JSON mode for automation; `--quiet` alone does not produce JSON.

## Suppress a document diagnostic

Use the exact code printed in the finding. A line marker must be on the same line
as the diagnostic; a file marker applies anywhere in that file.

```yaml
metadata:
  name: MY_APP # occ:ignore name-invalid
```

```yaml
# occ:ignore-file location-not-found
apiVersion: openchoreo.dev/v1alpha1
kind: Component
```

These are suppression snippets, not complete resource definitions.

| Comment | Effect |
| --- | --- |
| `# occ:ignore <code>` | Suppress that code on the same line. |
| `# occ:ignore <code1>, <code2>` | Suppress several codes on that line. |
| `# occ:ignore` | Suppress all document diagnostics on that line. |
| `# occ:ignore-file <code>` | Suppress that code throughout the file. |
| `# occ:ignore-file` | Suppress all document diagnostics in the file. |

Codes can be separated by commas, whitespace, or semicolons; `all` means all codes.
Markers must be YAML comments, not text inside a quoted value. Suppressed typo
diagnostics are also excluded from corresponding rename repairs.

Suppression does not bypass authentication, file-read/YAML-parse failures, or the
initial OpenChoreo-file check. Do not assume these document markers suppress
separate bundle-level pre-render/post-render findings. Prefer specific codes over
silencing every finding.

### Common diagnostic codes

| Code or pattern | Meaning |
| --- | --- |
| `missing-apiVersion`, `invalid-apiVersion` | Missing or invalid API version in a selected document. |
| `missing-kind`, `unknown-kind` | Missing or unrecognized resource kind. |
| `missing-metadata-name`, `name-invalid`, `name-too-long` | Invalid resource name. |
| `unknown-metadata-field`, `unknown-field` | Field not declared by the resource schema. |
| `duplicate-key` | Repeated YAML mapping key. |
| `missing-ref-kind`, `unknown-ref-kind`, `missing-ref-name` | Invalid resource-reference structure. |
| `location-not-found` | Referenced resource name not found in the local lookup scope; a warning. |
| `invalid-integer`, `negative-value` | Invalid literal numeric parameter. |
| `consecutive-blank-lines` | Repeated blank lines. |
| `cel-parse-error`, `cel-type-error` | Invalid CEL syntax or incompatible types/fields. |
| `cel-unknown-name`, `cel-unknown-function` | Unknown CEL identifier or function. |
| `cel-schema-invalid`, `cel-env-error` | Problem preparing schema-aware CEL validation. |
| `missing-<path>`, `empty-<path>`, `invalid-<path>` | Missing, empty, or invalid schema field; the code includes its path. |
| `not-openchoreo` | Explicitly selected file lacks an OpenChoreo API declaration. |

This table lists common codes, not every runtime/policy finding. Copy the actual
code from text output or JSON `ruleId`; schema paths and rendering codes depend
on the resource and rule involved.

## Validation before applying resources

```sh
occ apply -f ./manifests/project.yaml
```

`occ apply` validates the file before submitting resources to the control plane.
Validation errors block submission; warnings alone do not. This is a separate CLI
command: it requires `-f` or `--file`, so `occ apply project.yaml` is not equivalent.
It does not enable post-render checks automatically; run
`occ lint vali --detect --render <folder>` first when those checks are needed.

## Troubleshooting

| Problem | What to do |
| --- | --- |
| `occ` is not found | Add its directory to `PATH` or use the executable's absolute path. |
| Authentication is required | Run `occ login` with the same executable and intended context. |
| Folder needs `-b` or `-detect` | Use `--batch` for one directory or `--detect` for a tree. |
| No YAML files were found | Check the path, file extensions, and OpenChoreo `apiVersion` declarations. |
| A reference exists but is reported missing | Include its local definition in the lookup scope; CLI linting does not consume the extension's cluster feeds. |
| Rendering cannot find a Workload or type | Scan a common parent containing the Component and its definitions/dependencies. |
| A template version is unavailable | Use a matching `occ` binary or remove the explicit `--template-version` flag to use the configured/default version. |
| `--dry-run` is rejected | Pair it with `--fix`; it is a repair preview, not a deployment option. |
| JSON report is empty | Check stderr and the exit status for a failure before validation started. |
| Results differ from VS Code | Save files and compare template versions, dependency scope, cluster feeds, and whether rendering checks were enabled. |