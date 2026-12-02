---
title: "Ollama"
description: "Ollama models on the server, from Launchpad or Spotlight."
sidebar:
  order: 6.5
---

Ollama models on the server, from Launchpad or Spotlight. **Find** looks, read-only, for containers of an `ollama` image, at the host port that publishes Ollama's (a container started with `-p 11435:11434` is found on 11435), and for an `ollama` process on the server itself, with the port from its `OLLAMA_HOST`. Add any other instance by its port, and by its address when it runs on another machine of the server's network: Davish asks it its version first and remembers it for that server. When Docker needs sudo, Find says so and searches the containers once you give the sudo password.

Each instance lists its models with their size, parameters, quantization and when they changed, and which are in memory right now. **Pull model…** takes a name from ollama.com/library and shows its progress; the download runs on the server and keeps going when you close the window. **Update** pulls a model again and **Delete** removes one, each after showing the exact request. The **Playground** chats with a model, the reply as it comes, with what a reasoning model thinks folded away and the tokens per second; nothing is saved.

Davish talks to Ollama's API through your SSH connection, over a channel to the port as the server sees it: nothing is installed on the server and nothing listens on your computer. The server's SSH must allow port forwarding (`AllowTcpForwarding`, on by default). Pulls and deletes go in the Command log as the `curl` command that does the same from the server.
