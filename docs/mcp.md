# Using CombNote with AI tools

AI tools that support the Model Context Protocol (MCP) can work with your records: import data from another app or from tables, add an inspection you describe, or answer questions such as "Which hives had more than 3 mites per 100 bees in July?".

| The AI can | The AI cannot |
|---|---|
| read all records of the operation, including photos | delete anything |
| add and change apiaries, hives, queens, inspections, varroa counts, treatments and products, feedings, harvests and tasks | upload photos or assign tags |
| | manage members or tokens, or see other operations |

**Privacy:** the AI tool sends what it reads to the provider of its model, including addresses, notes and photos if it asks for them. With a model on your own hardware, the data stays with you.

## 1. Create a token

You must be an owner of the operation. Open the settings, then "API tokens":

- **Use:** choose "AI tools only". Even if somebody steals such a token, it cannot delete anything.
- **Role:** "Viewer" is enough for questions. Choose "Editor" for importing and adding records.
- **Valid until:** set a date, for example a week ahead for an import.

Copy the token. It gives access to the operation, so treat it like a password. You can revoke it on the same page at any time.

## 2. Connect the tool

The address is that of your server followed by `/mcp`, for example `https://bees.example.com/mcp`.

### claude.ai

1. Add a custom connector and enter the address.
2. Do not use a login. Add a request header instead: name `authorization`, value `Bearer cn_…` with your token.
3. Leave the confirmation for writing tools switched on, at least at the beginning.

In a Team or Enterprise plan, everybody in the organization uses the same token.

claude.ai connects from the servers of Anthropic, not from your computer. Your server therefore needs a public address with HTTPS. If you use CombNote only at home or through a VPN, it is enough if the reverse proxy publishes the path `/mcp`.

### Hermes

Hermes runs on your own machine, so a server in the home network is sufficient. Store the token in `~/.hermes/.env`:

```sh
COMBNOTE_TOKEN=cn_...
```

Add the server to `~/.hermes/config.yaml`:

```yaml
mcp_servers:
  combnote:
    url: "https://bees.example.com/mcp"
    headers:
      Authorization: "Bearer ${COMBNOTE_TOKEN}"
```

### Other tools

Any tool works that supports MCP over streamable HTTP and can send a fixed `Authorization` header. ChatGPT does not, because it accepts only OAuth.

## 3. Import existing data

CombNote has no fixed import format. The AI reads your source, whether it is a table, an export, a report or a screenshot, and saves the records through CombNote's tools.

1. **Make a backup**, as described in the [README](../README.md#data-and-backup). There is no undo for an import. For a first attempt, a separate operation is even better.
2. Give the AI the source and tell it what you want, for example:

   > Import the hives and inspections from this file into CombNote. First show me how you map the columns and what is unclear. Start with one hive.

3. **Check the first hive** in the app before the AI continues with the rest.
4. At the end, let the AI compare the number of records with the source, and look at some of them yourself.

The AI gives every record a key taken from the source. If an import stops halfway, repeat it: records that exist already are not created again.

Check treatment records especially carefully if the source is a photo or a screenshot. An AI can misread numbers, and these records are part of your legal documentation.

## Problems

| Problem | Reason |
|---|---|
| Status 401 | The token is missing, wrong, expired or revoked, or the word `Bearer` before it is missing. |
| Status 429 | The tool keeps trying with a wrong token. Correct the token; a valid one works immediately. |
| Status 404 | The address does not end in `/mcp`, or `COMBNOTE_MCP=false` is set. |
| The AI finds no tools for writing | The token has the role "Viewer", or the person who created it is only a viewer now. |
| "a record with this importKey was deleted in the app" | You deleted a record that was imported before. Tell the AI to use a new key if you want it back. |
