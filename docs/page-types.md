# Page Types

ExoDeck supports four primary types of pages to suit different kinds of information.

## Grid Pages

The default page type is a structured grid designed to organize various types of information into manageable sections.

- Click the **`+`** button on a Grid page (or press `+`) to create either a **Group** (to organize items) or a **Sticky Note** (a Markdown note card directly on the grid).
- Both **Groups** and **Sticky Notes** offer **Change color** and **Move to …** in their `⋯` menu, letting you pick from **No fill** (default for Groups) or a 4×4 grid of 16 theme-matched colors (Sticky Notes default to dark yellow in dark mode and light yellow in light mode).
- **Sticky Notes** render Markdown in view mode (including interactive checkboxes; internal page links open in the same tab and external links open in a new tab) and offer a `⋯` menu with:
  - **Edit** (`✎`): Edit the title and Markdown text in a borderless textarea.
  - **Change color**: Choose from **No fill** or the 4×4 color grid.
  - **Move to …**: Move the sticky note to another grid page in the same workspace.
  - **Delete box**: Delete the sticky note from the grid.
- Inside each Group, you can add different types of **Items**:
  - **Link**: A standard URL bookmark.
  - **Note**: A Markdown note item.
    - Clicking its icon toggles a compact inline preview on the card.
    - Clicking its title or edit icon (`✎`) opens the note full-screen with all Note Page features (split-pane editor, document outline, interactive checklists, editable tables, Mermaid diagrams, image uploads, and printing) and a breadcrumb header (`Workspace > Grid Name > Group Name > Note Name`).
    - Clicking the Grid Name or Group Name breadcrumb, pressing `Esc`, or using the browser **Back** button returns to the Grid page (and **Forward** re-opens the note).
  - **Task**: An actionable item with a checkbox and an optional due date. Overdue and due-soon tasks across visible workspaces are aggregated and surfaced via the notification bell in the top header.
  - **Password**: Securely store credentials with username, password, URL, notes, optional TOTP authenticator, and optional expiration date (alerts 3 days before expiration). Includes a built-in password generator and entropy meter.
  - **Token**: Securely store Personal Access Tokens and API keys (masked & encrypted) with optional expiration date, renewal URL, and description. Alerts appear in the global notification bell, the Navigator, and on the item itself starting **3 days before expiration**.
  - **Encrypted Note**: A Markdown note that is securely encrypted and opens full-screen using the same Note Page viewer and editor once unlocked.
- **Security & Vault**: To use **Password**, **Token**, and **Encrypted Note** items, enable the **Master Password Vault** for your workspace in Settings (⚙ -> Workspaces).
  - Employs KeePass-grade cryptography: **Argon2id** key derivation and **AES-256-GCM** authenticated encryption.
  - Credentials and sensitive notes are locked by default and masked until unlocked with your Master Password.
  - Keys remain only in memory while unlocked, automatically locking after 15 minutes of inactivity by default (configurable in Settings or `config.json` via `"vault_timeout_minutes"`).
  - Passwords and tokens copied to the clipboard are automatically cleared after 30 seconds.
- Open the `⋯` menu after the page name (or press `m`) and click **Edit** (or press `e`) to rename, add, remove, or rearrange groups and items on the page. Page actions such as Vault unlock/lock, Custom Sort, Outline, and Image Management also live in the `⋯` menu.

## Markdown Notes

Notes are dedicated pages for writing long-form text using Markdown.

- Excellent for documentation, journaling, or writing guides.
- Supports rich text formatting, syntax highlighting for code blocks, and diagrams (Mermaid).
- See [Using Markdown](/using-markdown) for examples.

## Whiteboards

Whiteboard pages integrate [Excalidraw](https://excalidraw.com/), providing an endless canvas for sketching and drawing.

- Ideal for flowcharts, diagrams, and visual brainstorming.
- Click **Edit** on a whiteboard page to unlock the drawing tools.
- Data is saved directly as `.excalidraw` JSON files within your workspace.

## Business Processes

Business Process pages integrate [bpmn-js](https://bpmn.io/), providing an interactive environment to view and model BPMN 2.0 diagrams.

- Ideal for process modeling, workflow specification, and business architecture.
- View mode enables smooth navigation, zooming, and panning across the diagram.
- Click **Edit** on a business process page to unlock the modeling tools.
- Data is saved directly as standard `.bpmn` BPMN 2.0 XML files within your workspace.
