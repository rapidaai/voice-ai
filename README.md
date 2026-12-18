<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/rapidaai/voice-ai/main/.github/banner-02.jpg">
  <source media="(prefers-color-scheme: light)" srcset="https://raw.githubusercontent.com/rapidaai/voice-ai/main/.github/banner-02.jpg">
  <img style="width:100%;" src="https://raw.githubusercontent.com/rapidaai/voice-ai/main/.github/banner-02.jpg" alt="Rapida banner">
</picture>

<h1 align="center">Rapida</h1>

<p align="center">
  <strong>Open-source voice AI orchestration you can own, control, and scale.</strong><br>
  Build, deploy, and observe real-time voice agents on your own infrastructure.
</p>

<p align="center">
  <a href="https://doc.rapida.ai">Documentation</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#integrations">Integrations</a> ·
  <a href="https://discord.gg/ZTZPsxD4St">Discord</a> ·
  <a href="https://rapida.ai">Website</a>
</p>

<p align="center">
  <a href="https://github.com/rapidaai/voice-ai/stargazers/"><img src="https://img.shields.io/github/stars/rapidaai/voice-ai?style=social&label=Star" alt="GitHub stars"></a>
  <a href="https://github.com/rapidaai/voice-ai/releases/latest"><img src="https://img.shields.io/github/v/release/rapidaai/voice-ai" alt="Latest release"></a>
  <a href="https://github.com/rapidaai/voice-ai/actions/workflows/github-code-scanning/codeql"><img src="https://github.com/rapidaai/voice-ai/actions/workflows/github-code-scanning/codeql/badge.svg" alt="CodeQL"></a>
  <a href="https://discord.gg/ZTZPsxD4St"><img src="https://img.shields.io/badge/Discord-Join%20us-5865F2?logo=discord&logoColor=white" alt="Discord"></a>
  <a href="https://twitter.com/rapidaai"><img src="https://img.shields.io/twitter/follow/rapidaai" alt="Follow on X"></a>
  <a href="https://deepwiki.com/rapidaai/voice-ai"><img src="https://deepwiki.com/badge.svg" alt="Ask DeepWiki"></a>
</p>

---

## Why Rapida

Rapida is a platform and a framework for production voice agents. It connects speech
recognition, language models, speech synthesis, and telephony into one real-time
pipeline, and gives you the dashboard, APIs, and observability to run it.

- **Own it.** Self-host or run managed. Data, credentials, branding, and deployment
  boundaries stay under your control.
- **Control it.** Pick your models, voices, prompts, and tools per assistant. Swap
  providers without rewriting your agent.
- **Scale it.** A Go and gRPC core built for low-latency streaming, with call logs,
  traces, metrics, and role-based access for teams.

Rapida is used to build white-label voice products for clients, internal AI operations,
and enterprise voice infrastructure.

## Features

| | |
| --- | --- |
| **Real-time voice pipeline** | Streaming STT → LLM → TTS with voice activity detection, end-of-speech detection, interruptions, and noise reduction. |
| **Phone and web channels** | Inbound and outbound calls over telephony providers and SIP, plus WebRTC and WebSocket for web and app clients. |
| **Bring your own models** | Hosted LLMs, speech providers, or your own endpoints through custom LLM, STT, and TTS providers. |
| **Tools and knowledge** | Give assistants tools to call and, in knowledge mode, retrieval over your documents. |
| **Observability** | Conversation logs, tool traces, latency breakdowns, and export to OpenTelemetry, Datadog, and cloud tracing. |
| **Teams and access control** | Organizations, projects, roles, and project API keys for multi-client delivery. |

## Quick start

Run the full platform with Docker in two commands.

**You need:** [Docker](https://docs.docker.com/get-docker/) with Compose,
[just](https://github.com/casey/just#installation), 16 GB of RAM, and 20 GB of free disk.

```bash
git clone https://github.com/rapidaai/voice-ai.git && cd voice-ai
just up-all
```

`just up-all` checks your environment, creates data directories under `~/rapida-data`,
builds every image, and starts the stack. The first build takes a while; later starts
reuse the cache.

Open the dashboard at **<http://localhost:3000>**, create an account, and add your
provider API keys from **Integrations**.

| Service | URL |
| --- | --- |
| Dashboard (UI) | <http://localhost:3000> |
| API gateway (nginx) | <http://localhost:8080> |
| Web API | <http://localhost:9001> |
| Integration API | <http://localhost:9004> |
| Endpoint API | <http://localhost:9005> |
| Assistant API | <http://localhost:9007> |

Check status with `just status`, follow logs with `just logs-all`, and stop everything
with `just down-all`.

**Knowledge mode** adds OpenSearch and the Document API (port 9010) for retrieval:

```bash
just up-all-with-knowledge
```

## Integrations

Every provider is configured per assistant from the dashboard.

| Category | Providers |
| --- | --- |
| **Language models** | OpenAI, Anthropic, Gemini / Google AI Studio, Google Vertex AI, Azure Microsoft Foundry, Cohere, OpenRouter, xAI, Custom LLM |
| **Speech-to-text** | Deepgram, AssemblyAI, Cartesia, Google, AWS, Azure, Groq, NVIDIA, Sarvam AI, Smallest AI, Speechmatics, Custom STT |
| **Text-to-speech** | ElevenLabs, Cartesia, Deepgram, Rime, Google, AWS, Azure, Groq, NVIDIA, MiniMax, Neuphonic, Resemble AI, Sarvam AI, Smallest AI, Speechmatics, 60dB, Custom TTS |
| **Telephony** | Twilio, Vonage, Telnyx, Exotel, Vobiz, Asterisk, SIP trunk |
| **Voice activity detection** | Silero, TEN, FireRed |
| **End-of-speech detection** | Silence based, Pipecat Smart Turn, LiveKit Turn Detector |
| **Noise reduction** | RNNoise |
| **Embeddings and reranking** | OpenAI, Cohere, Gemini |
| **Telemetry** | OpenTelemetry (OTLP), Datadog, AWS X-Ray, Google Cloud Trace, Azure Monitor |
| **Storage** | AWS, Azure Storage |

Missing one? See [Extend Rapida](#extend-rapida).

## Architecture

![Rapida platform architecture](.github/rapida-platform-architecture.svg)

| Service | Port | Language | Responsibility |
| --- | --- | --- | --- |
| `web-api` | 9001 | Go | Authentication, organizations, projects, access management, credentials |
| `assistant-api` | 9007, 4573, 5090/udp | Go | Voice orchestration, STT/TTS, telephony, SIP, WebRTC |
| `integration-api` | 9004 | Go | LLM provider integrations |
| `endpoint-api` | 9005 | Go | Endpoint management, invocation, caching, retries |
| `document-api` | 9010 | Python | Document processing and embeddings (knowledge mode) |
| `ui` | 3000 | React | Dashboard |

Services talk over gRPC and share PostgreSQL and Redis; knowledge mode adds OpenSearch.
Each service reads its settings from `docker/<service>/`, for example
`docker/assistant-api/assistant.yml`.

## Develop locally

Pick the loop that fits your change.

### Docker loop

Best for trying the platform or changing one service at a time.

```bash
just up-assistant        # Start one service (also: up-web, up-ui, up-db, ...)
just rebuild-assistant   # Rebuild and restart one service after a code change
just logs-assistant      # Follow one service's logs
just rebuild-all         # Rebuild and restart everything
```

### Host-native loop

Best for fast iteration. The Go services and the UI run on your machine with
[Process Compose](https://f1bonacc1.github.io/process-compose/installation/), while
PostgreSQL, Redis, and nginx stay in Docker.

**You need:** Go 1.26.12, Node.js 22.12 or later, Yarn 1.22.22, Python 3.10 to 3.14,
Process Compose, and Docker running.

```bash
brew install f1bonacc1/tap/process-compose   # or: go install github.com/f1bonacc1/process-compose@latest
just setup-local    # Data directories, Go modules, UI dependencies, and the Pipecat Smart Turn model
just dev-local      # Start the stack; Ctrl+C stops it in order
```

Services listen on the ports in the [architecture table](#architecture). Confirm they
are ready:

```bash
for port in 8080 9001 9004 9005 9007; do curl --fail -s "http://localhost:$port/readiness/" >/dev/null && echo "$port ready"; done
```

Notes:

- To run services in separate terminals instead, start PostgreSQL and Redis with
  `just deps`, then use `just run-web`, `just run-integration`, `just run-endpoint`,
  `just run-assistant`, and `just run-ui`.
- `just setup-local` installs only the Pipecat Smart Turn model. The LiveKit Turn
  Detector models (about 465 MB) ship in the Docker image; to use them on the host, set
  the `LIVEKIT_TURN_*_PATH` variables to existing model files. Reinstall the Pipecat
  model with `just setup-pipecat-model --force`.
- Knowledge mode runs on the Docker loop only. Stop with `just dev-local-down`, then run
  `just up-all-with-knowledge`.
- On Windows, use WSL 2 with Docker Desktop WSL integration.

### Checks

Run the same checks as pull request CI:

```bash
just ci-fast          # Go, UI, contract, workflow, and tooling checks
just ci-integration   # Build and verify the complete Docker stack
just ci-smoke         # API smoke tests against the complete stack
just ci               # Every CI lane, including security and native-runtime checks
```

Run `just --list` for every command.

## Troubleshooting

| Problem | Fix |
| --- | --- |
| Not sure what is wrong | `just doctor` checks Docker, disk space, data directories, and ports. |
| A port is already in use | Stop the other stack with `just down-all` or `just dev-local-down`, then find the owner with `lsof -nP -iTCP:<port> -sTCP:LISTEN`. |
| A service will not start | `just status`, then `just logs-<service>`, for example `just logs-assistant`. |
| `process-compose` is not found | Add the Go binary directory to `PATH`, or place the executable at `./bin/process-compose`. |
| Database connection fails | `docker compose exec postgres psql -U rapida_user -d web_db -c "SELECT 1"` |
| Start from a clean slate | `just clean` removes containers, volumes, and built images. Data under `~/rapida-data` is kept; delete that directory as well to reset all data. |

## SDKs and examples

| | SDK | Examples |
| --- | --- | --- |
| **React** | [rapida-react](https://github.com/rapidaai/rapida-react) | [rapida-react-recipes](https://github.com/rapidaai/rapida-react-recipes) |
| **Web widget** | [react-widget](https://github.com/rapidaai/react-widget) | [rapida-widget-recipes](https://github.com/rapidaai/rapida-widget-recipes) |
| **Node.js** | [rapida-nodejs](https://github.com/rapidaai/rapida-nodejs) | [rapida-nodejs-recipes](https://github.com/rapidaai/rapida-nodejs-recipes) |
| **Python** | [rapida-python](https://github.com/rapidaai/rapida-python) | [rapida-python-recipes](https://github.com/rapidaai/rapida-python-recipes) |
| **Go** | [rapida-go](https://github.com/rapidaai/rapida-go) | |

Installation and API reference: <https://doc.rapida.ai/api-reference/installation>.

## Extend Rapida

Each integration type has a guide covering provider metadata, UI configuration, backend
wiring, and tests. The guides are written for both developers and coding agents.

| Add a | Guide | Code |
| --- | --- | --- |
| Speech-to-text provider | [stt-integration](.claude/skills/stt-integration/SKILL.md) | `api/assistant-api/internal/transformer/` |
| Text-to-speech provider | [tts-integration](.claude/skills/tts-integration/SKILL.md) | `api/assistant-api/internal/transformer/` |
| LLM provider | [llm-integration](.claude/skills/llm-integration/SKILL.md) | `api/integration-api/internal/caller/` |
| Telephony provider | [telephony-integration](.claude/skills/telephony-integration/SKILL.md) | `api/assistant-api/internal/channel/telephony/` |
| VAD provider | [vad-integration](.claude/skills/vad-integration/SKILL.md) | `api/assistant-api/internal/vad/` |
| End-of-speech provider | [end-of-speech-integration](.claude/skills/end-of-speech-integration/SKILL.md) | `api/assistant-api/internal/end_of_speech/` |
| Noise reduction provider | [noise-reduction-integration](.claude/skills/noise-reduction-integration/SKILL.md) | `api/assistant-api/internal/denoiser/` |
| Telemetry | [telemetry-integration](.claude/skills/telemetry-integration/SKILL.md) | `api/assistant-api/internal/observability/` |

New to the codebase? Start with [system-understanding](.claude/skills/system-understanding/SKILL.md).

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull
request, and join [Discord](https://discord.gg/ZTZPsxD4St) to discuss ideas. Sharing
Rapida with your network or at events helps the project too.

Want to talk to the team? [Book a meeting](https://cal.com/prashant-srivastav-u8duzh/30min).

## Security

Please do not report security issues in public GitHub issues. Follow the private
reporting process in [SECURITY.md](SECURITY.md).

## License

Rapida is open source under the GPL-2.0 license with additional conditions:

- Open-source users must keep the Rapida logo visible in UI components.
- Future license terms may change; this does not affect released versions.

A commercial license removes branding requirements and allows closed-source use and
private modifications. Contact <sales@rapida.ai>. See [LICENSE.md](LICENSE.md) for the
full terms.
