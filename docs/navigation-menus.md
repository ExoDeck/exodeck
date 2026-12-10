# Navigation & Menus

## The Hamburger Menu (☰)

The hamburger button (**☰**) located in the top-left corner of the header opens the primary action menu. You can also open actions with their respective keyboard shortcuts.

### Menu Options

- **Add Page**:
  - **Add Grid (`g`)**: Creates a new grid dashboard page for organizing web links, bookmarks, and quick notes in customizable group boxes.
  - **Add Note (`q`)**: Creates a new full-page Markdown document with a built-in outline and WYSIWYG editor.
  - **Add Whiteboard (`w`)**: Creates an Excalidraw freehand drawing and diagramming whiteboard.
  - **Add Business Process (`b`)**: Creates a BPMN 2.0 process modeling diagram.
- **Navigator (`.`)**: Opens or toggles the floating navigator palette.
- **Switch Workspace (`#`)**: Opens the quick workspace search and selection overlay.
- **Tasks (`t`)**: Toggles the global Task drawer showing upcoming and overdue tasks across all workspaces.
- **Git Sync**: If Git synchronization is enabled for the active workspace, triggers a manual commit and sync.
- **Configuration**: Opens the main configuration modal (general appearance, themes, font sizing, and workspace management).
- **Help / Hide Help**: Toggles the built-in, read-only **ExoDeck** workspace. When Help is active, documentation pages appear in your sidebar alongside your regular workspaces. When other workspaces have pages, you can click **Hide Help** to return exclusively to your pages.

---

## Switching Between Pages

ExoDeck provides several fast ways to navigate between pages:

### 1. Sidebar Tree Navigation

- The left sidebar displays a hierarchical list of all pages in the active workspace.
- **Hierarchy via Slashing (`/`)**: You can organize pages into nested folders simply by including slashes in the page title (for example, `Work / Projects / Q4-Roadmap`). Folders can be expanded or collapsed.
- Click any page name to open it immediately.
- Use the **`x`** shortcut to collapse or expand all groups at once.

### 2. Global Search Overlay (`/`)

- Press the forward slash (**`/`**) key anywhere in the app to open the global quick search.
- Search matches both page names and individual links/items across your workspace.
- Use `ArrowUp` / `ArrowDown` to navigate results, and press `Enter` to load the selected item.

### 3. Floating Navigator (`.`)

- Press the period (**`.`**) key or click the **Page Name** pill in the top header breadcrumb bar to open the compact floating navigator palette.
- Navigate the full page tree using `ArrowUp` / `ArrowDown`, expand or collapse folders with `ArrowRight` / `ArrowLeft`, or switch workspaces with `Home` and arrow keys.
- Press `Enter` to open a page in the current tab, or `Ctrl` + `Enter` (`Cmd` + `Enter` on macOS) to open it in a new browser tab.

### 4. Direct URLs and Browser History

- Every page has a bookmarkable URL (e.g. `http://localhost:8000/Work/my-page` or `http://localhost:8000/ExoDeck/help`).
- The browser **Back** and **Forward** buttons work seamlessly to step through your page history and return to the parent Grid page from full-screen Grid Notes.

## Help & Documentation Mode

- **Automatic Onboarding**: When you first run ExoDeck or when no user workspaces contain pages, **Help** mode is automatically active, displaying the built-in **ExoDeck** workspace.
- **Toggling Help**: You can toggle the documentation on or off at any time using **☰ -> Help / Hide Help**.
- When Help is turned on, the **ExoDeck** workspace appears in your workspace selector, letting you browse documentation, shortcut references, and feature guides without interrupting your work.

## Archiving Pages

- **Archive / Unarchive**: Open the **`⋯`** page menu (in the page header or on a page row in the Navigator) and click **Archive** (or **Unarchive**) to move older pages out of your active navigation without deleting them.
- **Show Archived Pages**: Click the **Archive** icon button in the Floating Navigator (**`.`**) header bar to toggle archived pages on or off. When enabled, an **Archived** category appears at the bottom of the Navigator and archived pages are included in Global Search (**`/`**).
- **Direct URLs**: Archived pages keep their original URL slug so existing bookmarks and links continue to open them.

## Workspace Startpage

- **Set as startpage / Remove as startpage**: Open the **`⋯`** page menu (in the page header or on a Navigator row) on any active page and click **Set as startpage** to make it the workspace landing page. Click **Remove as startpage** to revert to the default alphabetical first page.
- **Indicator**: The active startpage displays a home icon in the Navigator and **Startpage: Yes** in **Page Info**.
- **Git Persistence**: Each workspace stores its startpage in a root `.exodeck.json` manifest file so the setting travels cleanly with Git repositories and Git Sync.
