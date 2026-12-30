# Wan video channels

Configure each provider as a video task (Sora) channel. Store its API key in the channel credentials. Clients submit through `POST /v1/videos` and query through `GET /v1/videos/{task_id}`.

| Public model | ArtsMCP mapping | WanAPI mapping |
| --- | --- | --- |
| `wan3.0` | `wan3.0-video` | `wan3.0-video` |
| `wan3.0-video-prime` | `wan3.0-video-prime` | `wan3.0-video-prime` |
| `wan3.0-video-nsfw` | `wan3.0-video-nsfw` | `wan3.0-video` |
| `wan3.0-video-prime-nsfw` | `wan3.0-video-prime-nsfw` | `wan3.0-video-prime` |

Set the ArtsMCP base URL to `https://ai.artsmcp.com` and the WanAPI base URL to `https://api.wanapi.app`. Configure model prices and channel access groups in the gateway. Enable WanAPI for the NSFW aliases after verifying generation access for the account. The adapter selects WanAPI's content-check setting from the public model alias.

The task retains its channel, mapped model, and upstream ID for polling. Clients can continue using the gateway task ID when multiple providers serve the same public model.
