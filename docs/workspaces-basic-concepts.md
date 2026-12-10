# Workspaces & Basic Concepts

## Workspaces

A **Workspace** is an isolated folder on your local drive containing a collection of pages and media files. You can configure multiple workspaces (such as `Default`, `Personal`, `Work`, or `Projects`) to cleanly compartmentalize your data.

Each workspace can have:

- Its own local folder path on your machine.
- A custom SVG icon for quick visual recognition.
- An optional KeePass-grade Master Password vault for encrypting sensitive credentials and notes.
- Automatic Git synchronization to back up and version your pages.

### Configuring Workspaces

Workspaces can be configured via the web interface or in `config.json`:

1. **In the Web UI**:
   - Open the hamburger menu (**☰**) in the top header and click **Configuration** (or click the gear icon **⚙**).
   - Select the **Workspaces** tab.
   - **Add a Workspace**: Click **+ Add Workspace**, specify a friendly display name (e.g. `Work`), and enter a folder path (absolute or relative to your configuration directory).
   - **Reorder**: Drag and drop the **☰** handle or use the `Up`/`Down` arrow keys while focused on the handle.
   - **Hide / Show**: Check **Hidden** to hide a workspace from navigation without deleting its data.
   - **Custom Icon**: Click on a workspace row to upload a custom `.svg` icon.
   - **Master Password Vault**: Set up or unlock a password vault for credentials and encrypted notes.
   - **Delete**: Click the trash icon to remove a workspace from ExoDeck (your local files on disk are preserved).
2. **In `config.json`**:
   Workspaces are defined under the `"workspaces"` key:

   ```json
   "workspaces": [
     {
       "name": "Personal",
       "path": "./data",
       "hidden": false
     },
     {
       "name": "Work",
       "path": "C:\\Users\\Username\\Documents\\WorkDeck",
       "hidden": false
     }
   ]
   ```

#### Using Workspaces

- **Switching**:
  - Click the **Workspace** pill in the top header breadcrumb bar to open the Workspace Switcher popup.
  - Press the **`#`** shortcut key anywhere to open the quick Workspace Switcher popup, filter by name, and press `Enter`.
  - Open the floating navigator (**`.`** or by clicking the **Page Name** pill) and click a workspace icon or press `ArrowRight` / `ArrowLeft`.
- **Creating Pages**:
  - When a workspace is active, create pages inside it using the hamburger menu (**☰**) or single-key shortcuts:
    - **`g`**: New Grid dashboard page
    - **`q`**: New Markdown Note page
    - **`w`**: New Excalidraw Whiteboard page
    - **`b`**: New BPMN Process Diagram

## Switching Between Workspaces

When you have multiple workspaces configured, switching between them is instantaneous:

1. **Workspace Breadcrumb Pill**: Click the **Workspace** pill on the left side of the top header bar to open the Workspace Switcher popup.
2. **Workspace Switcher Overlay (`#`)**:
   - Press the hash (**`#`**) key anywhere in the app to open the dedicated workspace switcher popup.
   - Type to filter your workspaces in real-time, then press `Enter` to jump directly to it.
3. **Floating Navigator Header (`.`)**:
   - Open the floating navigator with **`.`** or by clicking the **Page Name** pill in the top header.
   - Click the workspace icon tabs across the top, or use `ArrowLeft` / `ArrowRight` while the header is focused to cycle between workspaces.
4. **Hamburger Menu**:
   - Open **☰** and click **Switch Workspace (`#`)**.

## Hierarchical Virtual Folders

You can organize pages hierarchically by inserting slashes (`/`) into page titles. For example, naming a page `Projects / ExoDeck / Roadmap` will automatically group it into a collapsible folder tree in the sidebar.
