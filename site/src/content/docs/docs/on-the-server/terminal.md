---
title: "Terminal"
description: "xterm.js with tabs, copy/paste, GPU rendering, and an optional powerline prompt injected into bash at login, with nothing written on the server."
sidebar:
  order: 1
---

xterm.js with tabs, copy/paste, GPU rendering, and an optional powerline prompt injected into bash at login, with nothing written on the server.

**Copy and paste** with ⌘C and ⌘V on macOS, and with Ctrl+Shift+C and Ctrl+Shift+V or a right-click on Windows and Linux, where Ctrl+C stays the shell's interrupt. A program on the server that uses the mouse (tmux or screen with the mouse on, vim, htop, mc) takes a plain drag for itself: to select text there, hold ⌥ Option on macOS or Shift on Windows and Linux while you drag.

Settings → Terminal changes how it looks and what it keeps: a **color scheme** (Davish, Phosphor for green on black like an old CRT, Solarized or Dracula; any scheme but Davish draws on a solid background), a **font** installed on your computer (left empty, it uses the app's monospace font), the **cursor** (bar, block or underline, blinking or not), a **solid background** in place of the frosted glass (always on with GPU rendering, Performance → Solid fills or a color scheme) and how many lines of **scrollback** each tab keeps (1,000, 5,000 or 20,000). Every change reaches open tabs at once.

![Terminal, Git, Monitor and Files](../../../../../../assets/screenshots/en/desktop.png)

![Settings → Terminal with the Phosphor color scheme](../../../../../../assets/screenshots/en/settings-terminal.jpg)
