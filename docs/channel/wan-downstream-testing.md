# Wan 3 视频生成 API 接入指南

通过 `POST /v1/videos` 创建任务，保存返回的任务 ID。收到完成通知或查到 `completed` 后，用该 ID 下载视频。每次提交都可能产生费用。

## 1. 环境与鉴权

| 环境 | BASE_URL |
| --- | --- |
| 正式服 | `https://video.alltokenapi.com` |
| 测试服 | `https://alltokenapi-test.lumojewels.com` |

示例默认使用正式服。联调时请同时换成测试服地址和API Key。两个环境的 Key 和任务 ID 不互通。请在服务端保存 Key，仅向对应的网关发送 `Authorization: Bearer <API Key>`。

```bash
export BASE_URL='https://video.alltokenapi.com'
export WAN_API_KEY='<对接人单独发放的 Key>'

curl -fsS "$BASE_URL/v1/models" \
  -H "Authorization: Bearer $WAN_API_KEY"
```

从响应的 `data[].id` 选择已开通的模型。四个模型共用下面的提交、查询和下载接口。

## 2. 模型和报价

下表为美元每秒的标准价，实际扣费以账号分组和账单为准。NSFW 版本和各自的普通版本同价。

| 模型 ID | 版本 | 480p | 720p | 1080p |
| --- | --- | ---: | ---: | ---: |
| `wan3.0` | 普通版 | $0.050 | $0.100 | $0.200 |
| `wan3.0-video-prime` | Prime | $0.068 | $0.140 | $0.280 |
| `wan3.0-video-nsfw` | NSFW 版 | $0.050 | $0.100 | $0.200 |
| `wan3.0-video-prime-nsfw` | Prime NSFW 版 | $0.068 | $0.140 | $0.280 |

网关按输出分辨率计费，先按请求输出秒数加实际读取到的参考视频秒数预扣。上游返回有效的成片时长时，按实际用量差额结算。图片、参考音频和音频开关不另外加价。参考视频应使用可直接读取字节范围的公开 MP4/MOV，单条及合计均最多 15 秒，参考与输出合计最多 30 秒。示例为 2 秒 480p，按表计算普通版和普通 NSFW 为 $0.10，Prime 和 Prime NSFW 为 $0.136。

## 3. 提交视频任务

`POST /v1/videos`

| 字段 | 类型 | 要求 |
| --- | --- | --- |
| `model` | 字符串 | 必填，使用上表中当前 Key 可访问的模型 ID |
| `prompt` | 字符串 | 必填，描述画面及运动 |
| `duration` | 整数 | 可选，2–30 秒，默认 5 秒 |
| `resolution` | 字符串 | 可选，`480p`、`720p` 或 `1080p`，未提供分辨率或尺寸时默认 `1080p` |
| `callback_url` | 字符串 | 可选，网关发送任务终态通知的接收地址 |

以下示例提交一条普通版文生视频任务。

```bash
curl -sS -X POST "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $WAN_API_KEY" \
  -H 'Content-Type: application/json' \
  --data '{
    "model": "wan3.0",
    "prompt": "A blue ball rolls slowly across a white table. Static camera.",
    "duration": 2,
    "resolution": "480p"
  }'
```

如需使用其他版本，请将 `model` 改为当前 Key 已开通的完整模型 ID，例如 `wan3.0-video-nsfw`。

提交成功后保存响应中的 `id`。以下为响应节选。

```json
{
  "id": "task_example",
  "object": "video",
  "model": "wan3.0",
  "status": "queued"
}
```

提交超时且未收到任务 ID 时，先请对接人核查是否已受理。直接重提可能创建第二条计费任务。

### 图生视频与参考素材生视频

提交仍走 `POST /v1/videos`。媒体字段使用上游可直接下载的 HTTP(S) URL，并在任务结束前保持可访问。

| 字段 | 类型 | 用法 |
| --- | --- | --- |
| `first_frame` / `last_frame` | 字符串 | 首帧、可选尾帧。传尾帧时需同时传首帧 |
| `reference_images` | 字符串数组 | 最多 10 张参考图片。只传一张也属于参考模式 |
| `reference_videos` | 字符串数组 | 最多 5 个参考视频。也可使用 `videos` |
| `reference_audios` | 字符串数组 | 最多 5 个参考音频。也可使用 `audios` |
| `images` | 字符串数组 | 兼容字段。1 张为首帧，2 张为首尾帧，3–10 张为参考图片 |
| `ratio` | 字符串 | `adaptive`、`16:9`、`9:16`、`4:3`、`3:4`、`1:1` |
| `audio` | 布尔值 | `true` 开启、`false` 关闭。兼容 `generate_audio` |
| `seed` | 整数 | 0–2147483647，省略则由上游选择 |
| `prompt_extend` | 布尔值 | 提示词扩写，具体行为由上游决定 |
| `file` / `link` | 字符串 | 可选文档或网页参考 URL，二选一。上游可能有额外开放条件 |

首尾帧与参考素材分别用于不同模式，不能放在同一个请求里。仅传参考音频时，上游可能要求同时提供参考图或视频。

图生视频示例采用竖屏、静音和固定种子。请替换示例素材地址。

```json
{
  "model": "wan3.0",
  "prompt": "Keep the subject and composition of the first frame. Slowly push the camera forward.",
  "first_frame": "https://example.com/start.jpg",
  "ratio": "9:16",
  "resolution": "480p",
  "duration": 5,
  "audio": false,
  "seed": 12345
}
```

参考素材生视频（R2V）可以组合参考图、视频和音频。下例使用一张参考图和一段参考视频，参考视频时长也计费。请替换示例素材地址。

```json
{
  "model": "wan3.0-video-prime",
  "prompt": "Use the landscape from the image and the camera movement from the video.",
  "reference_images": ["https://example.com/landscape.jpg"],
  "reference_videos": ["https://example.com/camera.mp4"],
  "duration": 5,
  "resolution": "720p",
  "ratio": "9:16",
  "audio": true,
  "seed": 12345
}
```

## 4. 查询进度与接收回调

保存提交响应中的 `id`。始终在创建任务的环境中查询，使用同一把 Key。

```bash
export TASK_ID='<提交响应中的 id>'
curl -fsS "$BASE_URL/v1/videos/$TASK_ID" \
  -H "Authorization: Bearer $WAN_API_KEY"
```

| `status` | 客户端操作 |
| --- | --- |
| `queued`、`in_progress` | 每 5–10 秒查询一次，不要重复提交 |
| `completed` | 停止轮询并立即下载 |
| `failed` | 停止轮询，记录任务 ID 和错误信息 |

成功响应示例（节选）

```json
{
  "id": "task_example",
  "object": "video",
  "model": "wan3.0",
  "status": "completed",
  "progress": 100
}
```

**Wan 3 全系列在正式服的查询和回调中均不返回原厂链接。** 以 `status` 判断任务是否完成，看到 `completed` 后直接使用任务 ID 下载，无需等待 `video_url`。旧版查询也不应依赖 `result_url` 或原始上游数据。

**可选回调**　在提交请求中加入 `"callback_url": "https://example.com/hooks/video"`，替换为自己的公网 HTTPS 地址。网关在成功和失败时向该地址 POST JSON。按 `Idempotency-Key` 去重，持久化事件后尽快返回 HTTP 2xx。超时或非 2xx 可能触发重试。收到通知后，使用已保存的任务 ID 查询确认状态。没有收到回调时仍可轮询。

## 5. 下载成片

任务完成后，用创建任务的 Key 请求 `GET /v1/videos/{task_id}/content`。该接口直接返回视频文件，无需解析 JSON。

```bash
curl -fsS "$BASE_URL/v1/videos/$TASK_ID/content" \
  -H "Authorization: Bearer $WAN_API_KEY" \
  -o "wan-${TASK_ID}.mp4"
```

完整下载成功通常返回 HTTP 200。支持分段下载的资源可传 `Range: bytes=0-63` 检查，返回 HTTP 206 时只包含指定片段。请尽快将完整文件保存到自己的存储。下载失败时先用原任务 ID 排查，重新提交可能再次计费。

## 6. 常见问题

| 现象 | 处理方式 |
| --- | --- |
| HTTP 401 或 403 | 核对环境、Key、有效期、访问来源和模型权限。仅向网关发送 Key |
| 找不到任务 | 检查是否使用提交时的环境、账号和原始任务 ID |
| 提交失败 | 检查模型权限、可用额度、素材地址、时长及参数组合 |
| 已完成但下载失败 | 用原任务 ID 尝试网关下载，保留状态码和请求时间。请勿自动重新提交 |

反馈时提供模型 ID、任务 ID、时间及脱敏后的错误信息。请勿发送 API Key、完整签名链接或带凭据的请求日志。
