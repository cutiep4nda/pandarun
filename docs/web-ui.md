# Web UI

`make build` builds the UI and embeds it in the binary. It needs Node.js 22.18 or newer. `go build` alone also works, but without a previous UI build the start page only says that the UI is missing.

- `Ctrl+Enter` or `Cmd+Enter` runs the program. While it runs, the Run button stops it.
- In the editor, `Tab` indents. Press `Esc`, then `Tab` to move on with the keyboard.
- Code (per language), input, language, and theme are kept in the browser's local storage. They are sent to the server only for a run.
- Download saves the code under the language's `source_file` name, such as `main.py`. The browser makes the file itself.
- If the server has a token, the UI asks for it on the first run and forgets it when the tab is closed.
- The page loads nothing from other sites, and its Content-Security-Policy forbids it.

Syntax colors exist for the `python`, `javascript`, `c`, and `cpp` language IDs. Other languages work without colors and start with an empty editor.

## Development

Start a server on the default address, then run `npm run dev` in `web/`. Vite passes API requests on to the server.
