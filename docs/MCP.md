# Agents (MCP)

> **Experimental.** Agent access exists only in a Strom built with `STROM_EXPERIMENTAL=1`
> (see [Experimental features](EXPERIMENTAL.md)). In the Homebrew build and every normal build,
> `strom-server --mcp` refuses to start and the engine refuses agents' requests.

Strom includes a [Model Context Protocol](https://modelcontextprotocol.io) server, so Claude (Claude Desktop, Claude Code) and other MCP clients can search and understand your files through Strom: find documents, ask questions like "contracts with `<customer>` from 2026", see what a file is related to and why, list recent changes, and build a context pack for a project.

An agent cannot change, move, rename or delete a file. When an agent suggests a change (link a file to a project, rename it, file it somewhere else), the suggestion lands in Strom's Proposals inbox and nothing happens until you accept it there.

## Set it up

**Claude Code**

```sh
claude mcp add strom -- /Applications/Strom.app/Contents/MacOS/strom-server --mcp
```

**Claude Desktop:** open Strom › Settings › Intelligence › Agents and click **Add to Claude Desktop**. Strom shows you the change before it writes anything, and it backs up the old file first. You can also add this to `~/Library/Application Support/Claude/claude_desktop_config.json` yourself:

```json
{
  "mcpServers": {
    "strom": {
      "command": "/Applications/Strom.app/Contents/MacOS/strom-server",
      "args": ["--mcp"]
    }
  }
}
```

Then restart Claude Desktop. Other MCP clients use the same command: `strom-server --mcp` (MCP over stdio).

If Strom is running, the agent works with it. If Strom isn't running, the MCP server starts Strom in the background without a window, and stops it again when the agent disconnects.

## Choose what agents can see

At first, agents see **nothing**. Strom shares only the folders you allow:

- **Watched folders only.** Agents see only the folders Strom watches (Settings › Intelligence › Index; none until you choose).
- **Each folder has a privacy level** (inherited by subfolders):
  - **Off:** no AI at all. The folder is invisible to agents.
  - **Local** (the default): only models on your Mac. Agents can't see these folders unless you turn on **Allow MCP clients for local-only folders** in Settings › Intelligence › Privacy & Load. This setting is off by default, because an MCP client may send what it reads to a cloud model.
  - **Cloud:** cloud models are allowed, so agents can see these folders too.

To share a folder with agents, set it to **Cloud**, or turn on the setting for your local-only folders. If an agent asks for something outside what you shared, it gets the same answer as for something that does not exist.

The rules for agents:

- An agent sees only folders whose privacy level is Cloud. It sees Local folders only when "Allow MCP clients for local-only folders" is on (Settings › Intelligence › Privacy & Load). It never sees Off folders and never hidden files or folders (names starting with a dot).
- A shared folder inside a folder that is not shared is listed to the agent as its own root.
- An agent can read names, summaries, extracted text and passages of files it may see. So text of files in shared folders can leave the Mac with the agent.
- An agent gets no counts, names, settings or evidence from folders it may not see.
- An agent cannot change, move or delete anything and cannot accept proposals. It can queue a proposal for a file it may see; Strom writes the proposal's title itself and shows which agent sent it; agent proposals that would trash or merge are refused. All agents together keep at most 10 proposals open, so agents never take more than a third of the inbox; an agent is told when it has to wait for you.
- `strom_context_pack` made by an agent is a list of references: no file copies are written, at most 10 packs, each expires after 7 days.
- `strom_chat` works only with "Agents may use Strom's model" turned on (Settings › Intelligence › Agents).
- `strom_open` only asks Strom to show a file or folder the agent may see, and is rate-limited.
- Everything else in Strom is closed to agents, including what is new in 1.3.0: Collect, Tidy Folder, topic tags
  and Smart Folders, Strom Health and its report, configuration export and import, SharePoint addresses, the
  storage marks' details and the connection settings. An agent searches by meaning with `strom_search` and
  `strom_ask`, inside the folders it may see.

## What agents can do

| Tool | What it does |
|---|---|
| `strom_search` | Find shared files by name, by content (Spotlight) or by meaning. Optional: a folder, an entity or an extension |
| `strom_ask` | Ask a question in plain language and get the matching files |
| `strom_related` | Show the files related to a file, each with the reason |
| `strom_explain` | Explain why a file or folder is where it is, and what Strom Mind knows about it |
| `strom_entities` | List customers, projects, people, topics, years and document types |
| `strom_entity` | Show one entity with its files and a timeline by month |
| `strom_clusters` | Show the groups of files Strom has found, such as projects |
| `strom_recent_changes` | List files created or changed since a time, such as `24h`, `7d` or `2026-11-01` |
| `strom_context_pack` | Make a context pack (a reference list in `CONTEXT.md`) for files, an entity, a cluster or a question |
| `strom_list` | List a shared folder, or all shared folders |
| `strom_read_summary` | Show a file's details, Strom's summary, and a short excerpt (up to 1000 characters) of a text file |
| `strom_propose` | Suggest a change. It goes to your Proposals inbox |
| `strom_open` | Show a file or folder in the Strom window |
| `strom_passages` | Find passages in shared PDFs, Office files, e-mails and text files that answer a question, with their location |
| `strom_chat` | Ask Strom's own model for an answer with numbered sources |

Agents can also read these resources: `strom://entity/<name>`, `strom://cluster/<id>` and `strom://pack/<name>`.

People, threads and meetings that Strom Mind made from mail, calendar, contact and transcript files reach an agent
only when it may see at least one of those files, named only from them, without e-mail addresses, attendees or
places, and under an id such as `e:person:~3f9a…` (never by a name). A person those files name only by address is
an "Unnamed person".

Strom never sends anything to an agent on its own. Agents get only the answers to their own requests, and only about the folders you shared.
