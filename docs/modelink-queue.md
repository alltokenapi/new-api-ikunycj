# Modelink 异步图片和视频

在渠道管理中选择 **Modelink**，配置上游 API Key、允许使用的分组及模型。默认上游地址为 `https://api.modelink.ai`。每个启用的模型都需要在模型价格中设置固定单价。图片按张收费，每个任务生成一张。视频单价按秒填写，费用按提交时的时长计算。失败任务由 New API 的任务轮询流程退款。

## 提交

使用 New API 令牌，并将以下路径拼接到 `/modelink/queue/`。请求为 JSON，所有模型都要求 `prompt`。

| 模型 | 提交路径 |
| --- | --- |
| Nano Banana 2.1 | `google/nano-banana-2.1`、`google/nano-banana-2.1/edit` |
| Nano Banana 3 | `google/nano-banana-3` |
| GPT Image 2.5 | `openai/gpt-image-2.5/flare/text-to-image` |
| GPT Image 2.6 | `openai/gpt-image-2.6/flare/text-to-image`、`openai/gpt-image-2.6/flare/edit` |
| Seedance 2.0 | `bytedance/seedance-2.0/text-to-video`、`bytedance/seedance-2.0/reference-to-video` |
| Seedance 2.5 | `bytedance/seedance-2.5/text-to-video` |
| Seedance 2.5 Flash | `bytedance/seedance-2.5/flash/text-to-video` |
| Kling V4 | `kling/v4/text-to-video` |
| MiniMax H3 | `minimax/h3/text-to-video` |
| HappyWan | `alibaba/happywan/text-to-video` |

视频可指定 `duration` 和 `resolution`。编辑和参考生成路由要求 `image_urls`，接受 HTTPS 图片地址。查询时使用提交响应中的 `status_url` 和 `response_url`；它们都相对于 New API 实例。任务结果返回 `images` 或 `video`。处理中查询结果返回 HTTP 409，失败任务返回 HTTP 422。

目标分支的计费按提交参数执行。商业版的素材库、回调和基于上游用量的结算需要独立服务及相应计费支持。

## Ark 渠道

在豆包视频渠道启用以下模型，使用现有的 `/v1/videos` 或 `/v1/video/generations` 路由：

- `doubao-seedance-2-0-mini-260615`
- `doubao-seedance-2-5-260628`（含 4K）
- `doubao-seedance-2-5-flash-261115`（480p、720p）

将分辨率填入 `metadata.resolution`。如果按 token 结算，将基准档倍率配置为对应型号无视频输入、480p 或 720p 的价格倍率。
