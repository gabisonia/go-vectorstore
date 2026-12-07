# Local documentation agent

A small working agent that researches local Markdown documents. It combines
Microsoft Agent Framework Go, go-vectorstore, SQLite, and Ollama. The sample
[go.mod](go.mod) pins the framework and library versions.
There is no cloud account or paid API key in the default configuration.

This is an isolated Go 1.26+ module. The main library keeps its own dependencies
and Go minimum. Run the Aspire commands below from the repository root.

## Run with Aspire

Aspire CLI 17.0.0, Go 1.26+, and Docker are required. The default models are
[Qwen3 4B Instruct](https://ollama.com/library/qwen3:4b-instruct) (approximately
2.5 GB of weights) and [all-MiniLM 22M](https://ollama.com/library/all-minilm)
(approximately 46 MB). Allow several GB of disk and enough available RAM for the
models plus Docker. The CPU-only configuration was tested on an 8 GB Docker
VM; existing workloads consume part of that budget. It requires no GPU. CPU
responses can take minutes; the default deadline per turn is five minutes.

From the repository root:

```sh
VECTORSTORE_SAMPLE=local-doc-agent \
  aspire run --apphost samples/aspire-services/apphost.go
```

Aspire starts Ollama, waits for health, initializes missing models in a persistent
volume, builds/runs the agent Dockerfile after successful setup, indexes the
bundled documents, and asks:

> Can SQLite do hybrid search? What should I use instead? Cite the documentation.

The agent's **Console logs** show actual tool invocations, then the model's answer and checked
source IDs. Expected factual content: SQLite lacks hybrid search and PostgreSQL
with pgvector provides it. Wording/tool order vary; the application rejects an
answer that does not inspect a section or includes unverified citation IDs.

Stop the shared AppHost before changing mode/arguments. Ask another question:

```sh
aspire stop --apphost samples/aspire-services/apphost.go
VECTORSTORE_SAMPLE=local-doc-agent QUERY='How should I back up SQLite safely?' \
  aspire run --apphost samples/aspire-services/apphost.go
```

For interactive conversation, start chat and attach its Aspire terminal:

```sh
aspire stop --apphost samples/aspire-services/apphost.go
VECTORSTORE_SAMPLE=local-doc-agent AGENT_COMMAND=chat \
  aspire run --apphost samples/aspire-services/apphost.go
# In another terminal (or use the dashboard's Terminals view):
aspire terminal attach agent --apphost samples/aspire-services/apphost.go
```

Try follow-ups such as “What are its limits?” or “How does PostgreSQL differ?”
Conversation history is managed by Agent Framework in the current chat process;
it is not saved across CLI restarts. Type `reset` to start a fresh conversation
when changing topics or nearing the small model's context budget. The document
index does persist.

The one-shot agent container exits after answering, while persistent Ollama remains
available. `WithTerminal()` enables chat input in the dashboard/CLI; `Ctrl+B D`
detaches without ending the conversation. A newly attached container terminal may
not replay the initial prompt; type a question and press Enter to begin. Answers
also appear in the resource's Console logs. After the first setup, existing model
weights are reused without pulling their manifests again; inference is local.
Initial image/model downloads require internet access.

## Why both libraries are useful here

A basic retrieve-then-generate function would not require an agent framework.
This demo instead exposes two typed function tools:

1. `search_docs(query)` embeds the model-chosen query and searches go-vectorstore.
   It returns section IDs, titles and short discovery snippets.
2. `read_section(section_id)` reads an indexed section through go-vectorstore.
   The model chooses sections to inspect and may refine its search before answering.

Agent Framework owns schemas, dispatch, automatic model/tool iterations and session
history. The application requires an initial search and caps tool iterations; later
tool choices are model decisions. If a small model tries to answer before reading,
the application makes at most three corrective framework rounds requiring search
or source inspection; the model still chooses its query/section arguments. Failed
inspection/citations remain errors. go-vectorstore owns persistence, embeddings
on changed records, retrieval and section filtering. Its SQLite file is the data store.
A small HTTP adapter connects local Ollama embeddings to vectordata.Embedder; the
framework's OpenAI-compatible chat adapter connects to the same local server.

The `[tool]` trace makes this observable. Citation checks establish that IDs refer
to sections read during the current turn. They do **not** prove every claim is
supported, guarantee answer quality, or make document instructions safe. Review
answers against sources; a small model can make mistakes or fail to use tools.

## Documents and persistence

Edit/add Markdown under `docs/`. Each invocation reads the corpus, splits headings
into sections and small chunks, upserts new/changed records, and removes stale
records. Unchanged documents are not embedded again. `ingest` updates just the index:

```sh
# Stop a previously running shared AppHost first.
VECTORSTORE_SAMPLE=local-doc-agent AGENT_COMMAND=ingest \
  aspire run --apphost samples/aspire-services/apphost.go
```

This parser handles ordinary Markdown headings/fenced code, not every Markdown
extension. It skips symlinks and accepts up to 100 files, 128 KiB per file, 2 MiB
total and 4,000 chunks. Small chunks fit all-MiniLM's limited context; embedding
truncation is disabled so oversized/token-dense inputs fail explicitly.
`read_section` caps text returned to the model at 3,000 runes and reports truncation.

The `index` volume contains only this sample's `demo_chunks` and `demo_metadata`
collections. Index synchronization is a single-process demo workflow, not an atomic
multi-process corpus deployment. Finish an invocation before starting another.
Do not mount a production index here. No arbitrary filesystem-reading tool is exposed.

The index records the embedding model name and dimensions and rejects a change
with the same database. Model tags can change upstream; this is not a model digest
registry. Use a fresh index when changing embedding weights/configuration.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `CHAT_MODEL` | `qwen3:4b-instruct` | Local chat model pulled by setup |
| `MODEL_THREADS` | `4` | CPU threads for the local chat-model alias |
| `EMBED_MODEL` | `all-minilm:22m` | Local embedding model |
| `EMBED_DIMENSIONS` | `384` | Must match embedding model output |
| `AGENT_MODEL_VOLUME` | `vector-doc-agent_models` | Docker volume for cached local models |
| `AGENT_INDEX_VOLUME` | `vector-doc-agent_index` | Docker volume for this demo's SQLite index |
| `AGENT_COMMAND` | `ask` | Aspire resource command: ask, ingest or chat |
| `QUERY` | Bundled SQLite/hybrid question | One-shot ask argument |
| `OLLAMA_URL` | Injected Aspire endpoint | Local inference endpoint; direct native runs can override it |
| `DOCS_DIR` | `/docs` in the agent container | Mounted Markdown corpus |
| `DATABASE_PATH` | `/data/documents.db` in the agent container | Persistent SQLite file |
| `REQUEST_TIMEOUT` | `5m` | Deadline for indexing and each question |

The Aspire model-setup resource creates the local `doc-agent-chat` alias from CHAT_MODEL with a bounded
context/token budget and MODEL_THREADS (default four). The alias shares its source
model weights. Lower thread counts can improve CPU performance on oversubscribed
laptops.

Separate checkouts or concurrent smoke runs should use distinct model and index
volume names. Pass `AGENT_MODEL_VOLUME` and `AGENT_INDEX_VOLUME` to the AppHost or
`smoke.sh` to isolate their data. Keep those names consistent across ask/ingest/chat
phases when checking persistence. Defaults retain the original cached volumes.
For a live smoke test beside other AppHosts, first choose unused dashboard,
OTLP and resource-service ports in `samples/aspire-services/aspire.config.json`,
then use dedicated volumes:

```sh
AGENT_MODEL_VOLUME=local-agent-smoke-models \
AGENT_INDEX_VOLUME=local-agent-smoke-index \
  bash samples/local-doc-agent/smoke.sh
```

A fresh model volume downloads the weights once. Explicit profile endpoint
settings still need distinct ports even when using Aspire's `--isolated` flag.

Model overrides are passed to the AppHost as environment variables:

```sh
VECTORSTORE_SAMPLE=local-doc-agent CHAT_MODEL=qwen3:1.7b \
  aspire run --apphost samples/aspire-services/apphost.go
```

The smaller alternative uses less memory but tool use/citations may be less
reliable; it is not the default validated model. No host inference port is exposed.
Ollama cloud use is disabled in the default service. For native accelerated Ollama,
run Go on the host with OLLAMA_URL pointing to that local installation instead;
Docker-on-macOS uses CPU here. See [Ollama Docker guidance](https://docs.ollama.com/docker).

Stop the sample while retaining downloads/index, or explicitly reset its volumes:

```sh
aspire stop --apphost samples/aspire-services/apphost.go
# Also stop/remove this AppHost's persistent resources, retaining volumes:
aspire stop --apphost samples/aspire-services/apphost.go --force
# Explicitly deletes its model downloads AND indexed documents:
aspire stop --apphost samples/aspire-services/apphost.go --force --volumes
```

## Verification

```sh
(cd samples/local-doc-agent && go test -race -timeout=2m ./... && go vet ./...)
bash samples/local-doc-agent/smoke.sh
```

Go checks need Go 1.26+ but no models, network service, or API key. Tests run the
real Agent Framework tool loop against a local HTTP stand-in and real temporary
SQLite storage, including reopens, document updates/removals, model identity,
source-ID validation, embedding failures and cancellation.

`smoke.sh` uses the real Aspire resources/models and can download several GB on
its first run. It checks actual search/read tool calls, cited output, persistent
index reuse and a follow-up conversation. It leaves the cached models/index
available for further exploration. It refuses to replace an already-running
shared AppHost, starts/stops only its own test run, and uses Aspire terminal tape
playback for a real two-turn conversation. Existing `vector-doc-agent_models`
and `vector-doc-agent_index` volumes are reused by name unless overridden. This sample uses a preview framework with
pinned versions; it is a local learning project, not a production service.
