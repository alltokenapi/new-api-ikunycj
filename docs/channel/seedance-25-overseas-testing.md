# 海外版 Seedance 2.5 视频生成 API 接入指南

| 项目 | 值 |
| --- | --- |
| 正式服 | `https://video.alltokenapi.com` |
| 测试服 | `https://alltokenapi-test.lumojewels.com` |
| 模型 ID | `dreamina-seedance-2-5-260628` |
| 鉴权 | `Authorization: Bearer <API Key>` |
| API Key | 由对接人单独发放 |
| 首测规格 | 5 秒、720p、16:9、纯文本输入 |
| 首测预扣示例 | $1.156，约 578,000 额度 |

示例默认使用测试服。切换正式服时请同时替换 `BASE_URL` 和 Key。环境之间不能混用 Key 和任务 ID。实际扣费以账户分组和账单为准。网关先按分辨率和请求时长估算，带参考视频时读取视频时长。成功后用上游完成 token 和对应档位单价结算。上游未返回有效用量时保留估算价。首测可使用表中规格。

## 1. 设置环境变量并检查权限

```bash
export BASE_URL='https://alltokenapi-test.lumojewels.com'
export SD25_API_KEY='<Seedance 2.5 API Key>'

curl -sS "$BASE_URL/v1/models" \
  -H "Authorization: Bearer $SD25_API_KEY"
```

检查响应的 `data[].id` 包含 `dreamina-seedance-2-5-260628`。

## 2. 提交视频任务

```bash
curl -sS "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $SD25_API_KEY" \
  -H 'Content-Type: application/json' \
  --data '{
    "model": "dreamina-seedance-2-5-260628",
    "prompt": "A blue ball rolls across a white table. Static camera.",
    "duration": 5,
    "resolution": "720p",
    "ratio": "16:9"
  }'
```

成功响应包含本地任务 ID，保存 `id` 或 `task_id`。提交超时且未收到 ID 时，先请对接人确认是否已经受理，重提可能产生另一条计费任务。

### 图生视频与参考素材生视频

沿用 `POST /v1/videos`，图片、视频和音频均使用上游可直接读取的 HTTP(S) URL。保持地址有效直至任务完成。

| 参数 | 说明 |
| --- | --- |
| `first_frame`、`last_frame` | 首帧和可选尾帧。尾帧需要首帧，比例使用 `adaptive` |
| `reference_images`、`reference_videos`、`reference_audios` | 参考素材 URL 数组，每类最多 30、10、10 个。单张参考图仍是参考模式 |
| `images`、`videos`、`audios` | 也可传 URL 或 `{"url":"https://example.com/ref.jpg","role":"reference_image"}`，角色按素材类型指定。普通 `images` 单图为首帧、双图为首尾帧 |
| `omni_reference_task_type` | `reference` 显式参考，`auto` 由上游判断，`extend` 固定时长延长（需要参考视频和 `adaptive` 比例） |
| `ratio` | `adaptive`、`16:9`、`9:16`、`21:9`、`4:3`、`3:4`、`1:1` |
| `duration` | 固定 4–30 秒，默认 5 秒 |
| `resolution` | `480p`、`720p`、`1080p`、`4k`。预扣和结算按所选分辨率分档 |
| `audio` 或 `generate_audio` | `true` 生成声音，`false` 静音 |
| `output_format` | `mp4` 或 `mov` |
| `watermark`、`web_search`、`return_last_frame`、`seed` | 透传给上游。实际效果和返回字段取决于上游模型版本 |

首尾帧和参考模式分开提交。智能时长 `-1`、依赖智能时长的编辑以及使用草稿 ID 渲染正式成片暂未开放。

以下示例使用一张参考图，请替换示例素材地址。

```json
{
  "model": "dreamina-seedance-2-5-260628",
  "prompt": "Preserve the mountain landscape in the reference image. Slowly push the camera forward.",
  "reference_images": ["https://example.com/mountain.jpg"],
  "omni_reference_task_type": "reference",
  "duration": 5,
  "resolution": "720p",
  "ratio": "9:16",
  "audio": false
}
```

测试服已验证单图 R2V。5 秒、720p、9:16、关闭音频的任务返回 720×1280 MP4，文件只有视频轨。下载接口返回 HTTP 200，扣除 578,000 额度。

## 3. 查询进度与接收回调

保存提交响应中的 `id`。始终在创建任务的环境中查询，使用同一把 Key。

```bash
export TASK_ID='<提交响应中的 id>'
curl -fsS "$BASE_URL/v1/videos/$TASK_ID" \
  -H "Authorization: Bearer $SD25_API_KEY"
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
  "model": "dreamina-seedance-2-5-260628",
  "status": "completed",
  "progress": 100,
  "video_url": "https://media.example.com/clip.mp4?signature=example"
}
```

正式服已为 Seedance 开启原厂直链。任务成功且上游提供可下载链接时，查询响应和成功回调使用顶层 `video_url`。示例地址仅展示格式。测试环境或部分任务可能省略此字段，仍以 `status` 判断任务是否完成。

**可选回调**　在提交请求中加入 `"callback_url": "https://example.com/hooks/video"`，替换为自己的公网 HTTPS 地址。网关在成功和失败时向该地址 POST JSON。按 `Idempotency-Key` 去重，持久化事件后尽快返回 HTTP 2xx。超时或非 2xx 可能触发重试。收到通知后，使用已保存的任务 ID 查询确认状态。没有收到回调时仍可轮询。

## 4. 下载成片

**鉴权下载**　任务完成后，用创建任务的 Key 请求 `GET /v1/videos/{task_id}/content`。该接口直接返回视频文件，无需解析 JSON。

```bash
curl -fsS "$BASE_URL/v1/videos/$TASK_ID/content" \
  -H "Authorization: Bearer $SD25_API_KEY" \
  -o "seedance-25-${TASK_ID}.mp4"
```

**原厂直链下载**　如果查询响应中有非空的 `video_url`，可以直接用 HTTP GET 下载。保留原始地址和全部签名参数，不要重编码或拼接参数。请求该地址时不要携带网关 API Key。链接有效期由上游决定，请勿将链接存入公开日志。直链不可用时可尝试上面的网关接口，网关也可能依赖同一份限时资源。

完整下载成功通常返回 HTTP 200。支持分段下载的资源可传 `Range: bytes=0-63` 检查，返回 HTTP 206 时只包含指定片段。请尽快将完整文件保存到自己的存储。下载失败时先用原任务 ID 排查，重新提交可能再次计费。

示例使用默认 MP4。若提交时设为 `"output_format": "mov"`，请将文件后缀改为 `.mov`。反馈问题请带上任务 ID、时间和 HTTP 状态码，并隐藏 Key 和完整签名链接。

## 参考计费

| 分辨率 | 5 秒无参考视频预扣示例 | 无参考视频，美元／百万 token | 有参考视频，美元／百万 token |
| --- | ---: | ---: | ---: |
| 480p | $0.514 | $10.70 | $6.40 |
| 720p | $1.156 | $10.70 | $6.40 |
| 1080p | $2.843 | $11.70 | $7.00 |
| 4k | $4.568 | $4.70 | $2.90 |

文生视频、图生视频和仅含图片或音频的参考生成使用无参考视频单价。音频开关不改变单价。有参考视频时按上游计量结算，最低用量以返回的完成 token 为准。参考视频需为支持字节范围读取的公开 MP4/MOV，合计最多 30 秒。

[BytePlus 官方价格](https://console.byteplus.com/ark/region:ap-southeast-1/docs/model-pricing)
