# What is ExoDeck?

Built with a lightweight Go backend and a vanilla JavaScript and CSS frontend, ExoDeck delivers sub-second startup times, full offline capability, and zero cloud dependency.

ExoDeck is designed around three fundamental principles:

1. **Local-First & File-Based**: All your data lives directly on your local filesystem as plain, human-readable files (`.grid`, `.md`, `.excalidraw`, `.bpmn`). There are no databases to maintain, no proprietary formats, and no vendor lock-in.
2. **Fast & Lightweight**: With no heavy frameworks (no React, Angular, or Vue), ExoDeck launches instantly, uses minimal memory, and responds immediately to your input.
3. **Privacy & Security First**: With built-in KeePass-style Master Password vaults utilizing Argon2id and AES-256-GCM encryption, your confidential credentials, OTP secrets, and sensitive notes stay protected on your device.

## Typical Use Cases

- **Browser Start Page & Bookmarks Cockpit**: Replace cluttered browser bookmarks with structured, searchable link dashboards organized into groups and cards.
- **Personal Knowledge Management (PKM)**: Maintain a personal wiki, meeting minutes, daily logs, and technical notes with syntax highlighting, auto-calculating tables, and media embeds.
- **Visual Thinking & Architecture Diagrams**: Sketch system architectures, user journeys, wireframes, and concept maps with infinite-canvas Excalidraw whiteboards.
- **Business Process Modeling**: Document workflows, business procedures, and systems integration flows with interactive standard BPMN 2.0 diagrams.
- **Cross-Workspace Task Tracking**: Keep track of todos and deadlines with an integrated global task list, due-date notifications, and overdue badges.
- **Secure Password & Credential Vault**: Keep login credentials, OTP tokens, and sensitive notes encrypted within workspace vaults without exposing plaintext secrets in configuration files.
