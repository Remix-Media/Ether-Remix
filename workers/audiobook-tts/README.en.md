# EPUB → audio worker for Ether-Remix

[Français](README.md) · [Ether-Remix](https://github.com/Remix-Media/Ether-Remix) · [Ether upstream](https://github.com/braedonsaunders/ether)

Optional Docker worker, independent from Ether. Convert only EPUBs you are authorized to process. Piper runs on CPU without an LLM or GPU. Connect it under Sources > Audiobooks; open conversion under Content > Audiobooks, Playback > Audio or Activity > Listening. Jobs and generated files are administrator-only and are not automatically shared as a viewer library.

## Local Piper: install from Remix

Under **Sources > Audiobooks**, choose **Local Piper — managed by Remix**, select a voice, review its model card and click **Install and enable Piper**. Progress separates engine installation from voice download. **Test and prepare conversion** then starts the engine. No Dockge, Docker socket, root privilege or extra container is required.

Remix Docker images include Python 3, venv and required system libraries. Piper and its Python dependencies are installed on demand from PyPI into a private environment. Voice size and SHA-256 are verified; model cards are preserved. Files live under `audiobook-tts/` in Remix's data directory: `runtime/`, `voices/`, `app/` and `data/`. Allow space for the engine, about 61 MiB per voice, and up to 4 GiB for conversions.

Native binaries require **Linux with Python 3, venv and FFmpeg** (Remix's adjacent bundled FFmpeg is used). Missing prerequisites or unavailable binary wheels produce a retryable error; the installer never uses sudo to install system packages. Windows and macOS currently use an external worker. Local mode does not include Kokoro or paid APIs.

The child uses a Unix socket in a temporary 0700 directory, an ephemeral secret and no TCP port. It has two compute threads, one synthesis lane, reduced scheduling priority and a 3 GiB virtual address-space ceiling; these are not independent cgroup limits. The loaded model is released after 60 seconds without synthesis. Disabling stops the process and cancels installation, preserving voices and conversions; interrupted local work resumes when the engine starts again. Disable before installing another voice.

Disabled means no download or child process. Voice downloads follow Remix routing; PyPI and `files.pythonhosted.org` must use the same route for Python installation, otherwise setup fails explicitly. Personal pip settings are not imported and network protections are preserved.

## External server: Remix-compatible Compose

A Piper CLI or Wyoming server alone does not expose the expected EPUB API. This worker provides that API, authentication, durable segments and export. Arbitrary Piper servers are not claimed compatible. Speech-compatible endpoints are configured **inside this worker**, not entered as Wyoming URLs in Remix.

Check out the repository, open `workers/audiobook-tts/`, copy `.env.example` to `.env`, generate a secret (`openssl rand -hex 32`), then deploy [compose.yaml](compose.yaml), for example with `docker compose up -d --build`. Dockge is an option, not a product requirement. The build uses this folder's Dockerfile and sources.

The Compose persists voices in `tts-voices` and installs French Siwis and English Lessac on first start, verifying SHA-256 and preserving model cards. Review voice terms: [Siwis](https://huggingface.co/rhasspy/piper-voices/blob/main/fr/fr_FR/siwis/medium/MODEL_CARD), [Lessac](https://huggingface.co/rhasspy/piper-voices/blob/main/en/en_US/lessac/medium/MODEL_CARD). Set `TTS_INSTALL_VOICES` to select downloads. For your own models, set `TTS_INSTALL_VOICES: ""` and replace `/voices` with a read-only bind mount.


## Deployment

Deploy `compose.yaml` through your stack manager (Dockge-Enhanced where required). Check listening, published and reserved ports before publishing one. No host port is published by default: attach Remix and the worker to a common private network. Use authenticated HTTPS for a remote machine; keep certificate validation enabled.

1. Set `TTS_TOKEN` to a random secret of at least 32 characters outside Git.
3. Enable the worker in Sources > Audiobooks, enter its URL (`http://audiobook-tts:8080` on a private Docker network) and token, save, then test. Remix seals the token in its secret store and never returns it to the browser. Changing the endpoint requires a new token.
4. Open conversion, load the worker, choose a voice and upload an EPUB (maximum 25 MiB). Voice preview creates a small job with fixed French/English text.

For Kokoro, build with `KOKORO: "true"` and set `TTS_KOKORO: "true"`. CPU dependencies and models are larger. On first use, Kokoro downloads its official models into `/data/models` using Hugging Face; warm this cache before offline operation. Available voices: `ff_siwis`, `af_heart`, `bf_emma`. Book text remains local. Size RAM limits after measuring your machine.

## Jobs, playback and export

The worker reads EPUB spine order without extracting files or following external links. Encrypted EPUBs, XML entities, unsafe paths and oversized archives are rejected: at most 4,000 entries, 100 MiB expanded, 8 MiB per entry, 2 million text characters and 500 chapters. Normalized text is split into segments of at most 600 characters.

One synthesis lane runs at a time. SQLite persists jobs, priorities and completed segments; WAV files become available through atomic rename. Chapter priority takes effect after the current segment and precedes other pending work. Pause lets the current segment finish. Restart regenerates unfinished local segments and preserves completed audio. Changing voices creates a separate job and retains the old version.

Playback starts with a ready segment and advances if the next one is ready. Highlighting follows the active text segment, not individual words. Conversion-panel playback has its own lifecycle, separate from library resume. Export the M4B and add it to a local library for normal library playback tracking; no automatic import occurs.

Once all segments are ready, export produces AAC M4B with chapters, title, author and an AI-generated narration notice. Downloads require administrator authentication. Browser downloads buffer the exported file in memory; for very long books, use an authenticated direct worker download.

## Resources and cleanup

Compose limits: 2 CPUs, 2 GiB RAM, 128 processes, non-root user, read-only root filesystem, no Docker socket. Synthesis concurrency is fixed at one; never start multiple Uvicorn processes against the same data. `TTS_MAX_STORAGE_MB=4096` gates new work, including model cache. Each segment requires a 20 MiB reserve, and export reserves the WAV total size. This application quota is not a strict filesystem quota: use a volume/filesystem quota when a physical ceiling is required.

`TTS_CACHE_DAYS=30` removes completed jobs and files after that many days without updates; `0` disables automatic cleanup. Paused/failed jobs remain. `DELETE /jobs/{id}` explicitly removes jobs except during active synthesis. At most 100 jobs may be stored. After deletion, SQLite keeps the opaque ID in `job_ids` to prevent reuse. This table contains no book titles or text. Cleanup never resets the cumulative API reservation ledger. Back up `/data` with a consistent SQLite backup.

Remix starts only its managed local process; the external worker is started by its own deployment. Closed panels do not poll it. A five-second refresh runs only for active conversions in an explicitly connected panel.

## OpenAI-compatible remote speech

Disabled by default. Configure these worker environment variables explicitly:

```yaml
TTS_REMOTE_ENABLED: "true"
TTS_REMOTE_URL: "https://your-provider.example/v1"
TTS_REMOTE_MODEL: "your-speech-model"
TTS_REMOTE_VOICES: "your-voice"
TTS_REMOTE_KEY: "${TTS_REMOTE_KEY}"
TTS_REMOTE_COST_PER_MILLION_CHARS: "20"
TTS_REMOTE_TOTAL_BUDGET: "5"
```

Prices above are examples, not provider rates. Configure a conservative character price including margin in the intended currency. Each remote conversion or preview additionally requires explicit text consent and a per-job budget. Before sending a segment, its estimated cost is durably reserved against both job and worker budgets. Failed/interrupted calls retain reservations because billing may already have occurred. Interrupted remote synthesis becomes an error after restart and requires explicit retry.

Caps apply to **character-based estimates**, not the provider invoice. For duration/token billing, configure a conservative upper rate and enforce a provider-side spending limit too. Minimum charges, taxes and price changes are not calculated. Application logs contain neither credentials nor book text.

The supported contract is `POST /audio/speech` returning binary MP3; redirects are refused. [OpenAI documents this API](https://developers.openai.com/api/reference/resources/audio/subresources/speech/methods/create), but announces [legacy Speech model shutdown on January 6, 2027](https://developers.openai.com/api/docs/guides/text-to-speech). No OpenAI model is selected by default; the replacement Realtime workflow is not implemented. [OpenRouter has a real TTS API](https://openrouter.ai/docs/guides/overview/multimodal/tts): select an MP3-capable speech model and supported voice, not a chat model. Validate your actual provider configuration separately; automated tests transmit no book to remote providers.

## API and verification

Every route, including health and files, requires `Authorization: Bearer ...`. No query-string credentials or public CORS. Routes: `GET /health`, `GET/POST /jobs` (raw EPUB body), `GET/DELETE /jobs/{id}`, `POST /jobs/{id}/action` (`pause`, `resume`, `priority` with `chapter`), `POST /jobs/{id}/voice`, `POST /preview`, `GET /jobs/{id}/segments/{idx}`, `POST/GET /jobs/{id}/export`.

```sh
python -m unittest discover -s tests -v
```

Tests use simulated synthesis and real FFmpeg export to cover archive limits, HTTP authorization, consent, restart, priority, voice versions and budgets. They are not Piper/Kokoro performance measurements.

## Credits and licenses

[Current Piper, OHF-Voice/piper1-gpl](https://github.com/OHF-Voice/piper1-gpl) (GPL-3.0), [Kokoro](https://github.com/hexgrad/kokoro), its weights/voices, FFmpeg and Python dependencies remain separate projects. Review model/voice licenses. Redistributing the Piper image requires complying with GPL obligations, preserving notices and providing corresponding source access. Books have their own rights. No direct Plex, Jellyfin, Stremio, Vox or VyseTV compatibility is claimed.

Run local benchmarks inside the deployed container: `python benchmark.py piper fr_FR-siwis-medium fr`, then `python benchmark.py kokoro ff_siwis fr` (and EN voices). JSON separates cold loading and warm synthesis, CPU/wall time, audio duration, generation speed and process peak RSS. Record Docker limits and host CPU too; cumulative process RSS is not total container memory.

Consent is bound to the provider URL and model. Configuration changes block remaining remote segments; create a newly consented voice version to use the new provider.

Allow about 3 GiB of memory for the Kokoro worker. Its English spaCy model is installed at build time so the container stays read-only. The `/tmp` tmpfs permits loading phonemizer's temporary eSpeak library copy and remains capped at 64 MiB.

## CPU measurements on Garuda

Measured on 12 December 2026 in the Docker worker, capped at 2 CPUs and 3 GiB, using original synthetic texts of about 200 characters. The first run includes engine loading; previously downloaded weights remain cached. These small samples do not predict every book.

| Engine | Voice | Cold s | Warm s | Audio / wall (warm) | Peak MiB |
|---|---|---:|---:|---:|---:|
| piper | fr_FR-siwis-medium | 3.65 | 2.70 | 5.03× | 250 |
| piper | en_US-lessac-medium | 3.31 | 2.40 | 4.54× | 253 |
| kokoro | ff_siwis | 13.81 | 6.08 | 2.14× | 1853 |
| kokoro | af_heart | 12.53 | 6.55 | 2.00× | 1753 |

Local and external modes keep separate queues. Switching modes does not move or delete conversions. For SeerrNG requests, Remix reserves a job ID before sending the EPUB to local Piper. If the reply is lost, Remix looks for this ID and voice in the queue. Only the private Unix socket worker accepts the `X-Remix-Job-ID` header. Reusing an ID returns HTTP 409. The local worker records reservations in `job_ids`. It can retire an unused reservation to block delayed uploads before a retry. Unknown IDs and accepted jobs, including deleted jobs, do not qualify for retry.

When Remix recognizes the previous unmodified installation, it runs the compatible scripts from a private temporary directory and keeps existing voices and conversions. Installed scripts stay unchanged. For another version shown as uninstalled, back up any customized scripts and use the install button to refresh the worker.

![Local installation](../../docs/assets/screenshots/piper-local-install-en.png)
