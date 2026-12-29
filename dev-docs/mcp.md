# /mcp: the texts for AI agents

`https://tipitaka.app/mcp` is a [Model Context Protocol](https://modelcontextprotocol.io) server (streamable HTTP, stateless,
JSON answers, no login, read-only) in `server/mcp.go`, on the official Go SDK. It runs in the same process as the site
and calls the same engine operations.

| Tool | Does |
|---|---|
| `search` | words, titles and references ("MN 10") → texts, with the number of hits and a snippet |
| `fetch` | a text by id, url or reference, a chunk (about 10,000 characters) at a time; `metadata.next` reads on |
| `commentary` | the glosses of a passage: quoted words and what the Aṭṭhakathā (Ṭīkā) says about them |
| `dictionary` | grammar, compound split, DPD, the other dictionaries by language |
| `contents` | the tree |

- `search` and `fetch` have the names and result shapes ChatGPT expects (`results[{id,title,url}]`; `{id,title,text,url,metadata}`):
  do not rename their fields. The SDK sends every answer twice, as structured content and as the same JSON in text.
- An id is a key of the site, `#p<paragraph>` for a place in it. References are resolved in `server/engine/refs.go`: this
  edition counts inside its volumes and a few numbers of SN, AN, Snp, Thag and Thig differ from other editions, so those answers
  carry a note.
- The descriptions and `mcpInstructions` are what an agent reads to choose a tool: they are part of the behaviour.
- `search` tells the agent what lies next to its query instead of guessing what it meant (`searchHints`): matches by
  collection (also those not searched), the forms an exact search left out (anattā: 49 x anattāti), the count of every word
  of a rare phrase, the suttas before and after a reference whose number differs between editions. A new corner case belongs
  here, as a fact the agent can use, not as a special rule. The extra searches have 3 s together.
- Limits: 2 tools at once (`guard.mcp`, apart from the slots of the visitors), 15 s per call, 64 KB per request.
- Counted on /stats under "AI agents": the tool and whether a search found something, never the query.
- A browser that opens /mcp is sent to the help section `#agents`.
- Agents call from data centres: if Cloudflare challenges them, /mcp needs an exception there or a name outside the proxy.

Try it: `npx @modelcontextprotocol/inspector`, or `claude mcp add --transport http tipitaka-local http://127.0.0.1:8402/mcp`.
