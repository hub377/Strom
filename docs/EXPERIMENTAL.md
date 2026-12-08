# Experimental features

> **Not in the Homebrew build.** Everything on this page is experimental and is compiled in only when you build
> Strom yourself with `STROM_EXPERIMENTAL=1`. A normal build contains none of this code: it never starts or asks a
> language model, refuses agents, and never asks macOS for the camera. Experimental features may change or be
> removed at any time.

Strom Mind, Tree and Net work fully without anything on this page: see the [user guide](USER_GUIDE.md#8-strom-mind).

## Build an experimental Strom

```sh
STROM_EXPERIMENTAL=1 bash build-strom.sh
```

See [Building and releasing](BUILDING.md) for requirements and the other build options.

| Feature | What it adds |
|---|---|
| [Language models](#language-models) | Ollama, Apple's on-device model, LM Studio or any OpenAI-compatible server, and (opt-in) Claude or OpenAI, to make Strom Mind smarter |
| [Chat with your files](#chat-with-your-files) | Answers about what is inside your files, with citations |
| [Ask, context packs, gardener](#ask-context-packs-and-the-gardener) | Plain-language questions, hand-off packs for an LLM, periodic structure reviews |
| [Agents (MCP)](MCP.md) | Claude Desktop, Claude Code and other MCP clients can search and understand your files through Strom |
| Pilot | Steer the tree with your hands in front of the camera (off until you start it; on-device, nothing stored) |

## Language models

Settings › Intelligence › **Models**. The default is **Ollama** on this Mac, with models picked by memory size:

| Mac memory | Quick tasks | Summaries and gardener | Meaning index |
|---|---|---|---|
| 8 GB | qwen3.5:4b | qwen3.5:4b (gardener on demand) | embeddinggemma |
| 16 GB | qwen3.5:4b | gemma4:12b | qwen3-embedding:0.6b |
| 32 GB+ | qwen3.5:4b | qwen3.8:27b | qwen3-embedding:0.6b |

Model names are settings: change them as better models appear. Other providers: Apple's on-device model (Apple
Intelligence, macOS 26 or later), LM Studio or any OpenAI-compatible local server, and, opt-in, Claude (Anthropic
API) or OpenAI. API keys are stored in the macOS Keychain.

- **Install Ollama** from [ollama.com](https://ollama.com). Strom detects it and offers the right models for
  your Mac.
- If Ollama is installed but not running, Strom starts it in the background when needed (turn this off with
  "Start Ollama automatically when Strom needs it"). **Start Ollama** and **Stop Ollama** are in Settings ›
  Intelligence › Models. Ollama keeps running after Strom quits, unless you turn on "Stop Ollama when Strom quits".
- Turn off **Use AI models** to use only the built-in engine and rules.
- **Tasks:** provider and model per task (embeddings, extraction, labels, questions, gardener, chat), each with a
  fallback chain.
- Indexing runs when the Mac is on power and idle, by default.

### Privacy levels with models

| Level | Strom Mind reads the content | Model on this Mac | Model elsewhere or in the cloud | Agents |
|---|---|---|---|---|
| **Off** | no | no | no | no |
| **Local** (default) | yes | yes | no | only with "Allow MCP clients for local-only folders" |
| **Cloud** | yes | yes | yes | yes |

"On this Mac" means a model server at `localhost`, or Apple's on-device model; a model server on another computer
counts as cloud, and so does one of Ollama's cloud models (a tag such as `example:120b-cloud`), which Ollama sends
on to its online service. With a cloud model, Strom may send file names, paths and up to 20 KB of text per file from
*Cloud* folders only. Every model request is listed in Settings › Intelligence › **Log**. Details:
[PRIVACY.md](../PRIVACY.md#strom-mind).

## Chat with your files

Chat answers questions about what is inside your files. Ask in the **Chat** panel (⌥⌘J), and Strom finds the
passages that answer the question and cites the files.

- The default scope is the folder in view (all files at Home or on a volume root). **Answer from** switches to all
  files, a selection, an entity or a cluster.
- Drop files or folders into the chat, or use **Add selection**, to ask about just those.
- Click a citation number to open the file at that spot.
- With a model, the model writes the answer. Without one, Strom lists the most relevant passages.
- Other forms of the words you ask about count too, in Czech, German and English
  ([word forms](USER_GUIDE.md#word-forms)).
- Strom reads PDF, Word, Excel, PowerPoint, OpenDocument, e-mail, HTML, Markdown, RTF and plain text.
  **Settings › Intelligence › Index** shows what is indexed and what could not be read.
- Chat history is kept by default; clear it or turn it off in the chat panel. When you set a folder to Off,
  each conversation loses the first answer that drew on that folder's files and everything after it (a
  conversation that began with them is deleted), and an earlier answer is sent along with a follow-up only to a
  model the folders it came from still allow. An answer still being written when you delete its conversation,
  clear the history, or forget or turn Off a folder it draws on is not saved.

## Ask, context packs and the gardener

- **Ask** (⇧⌘Space): type a question like "contracts with Example Client A from 2026" and get a virtual folder of
  the real files. With a model, the Ask mode can also answer in words. An Ask result can be collected into a folder
  or saved as a Smart Folder. In a normal build there is no Ask: ⇧⌘Space opens
  [search by meaning](USER_GUIDE.md#search-by-meaning), which needs no model.
- **Context packs**: one click assembles `CONTEXT.md` and `context.json` for a project, an entity or a
  selection, ready to hand to an LLM.
- **Gardener**: a periodic review by the model of your choice, which suggests a better structure. Its suggestions
  go to the Proposals inbox like any other.

## Agents (MCP)

See **[Agents (MCP)](MCP.md)**: how to connect Claude Desktop, Claude Code and other MCP clients, what agents can
see, and the 15 tools they get.
