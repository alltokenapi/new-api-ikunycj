# Seedance 地区与客户资源

| 渠道 | 模型 ID 或队列路径 | 凭据 |
| --- | --- | --- |
| 火山官方 | `doubao-seedance-*`，提交到 `POST /v1/videos` | 火山方舟 API Key |
| BytePlus 官方 | `dreamina-seedance-*`，提交到 `POST /v1/videos` | BytePlus ModelArk API Key |
| Modelink 火山版本 | `/modelink/queue/bytedance/seedance-…/text-to-video` | 对应 Modelink 渠道的 API Key |
| Modelink BytePlus 版本 | `/modelink/queue/byteplus/seedance-…/text-to-video` | 对应 Modelink 渠道的 API Key |

官方 BytePlus 渠道使用 `https://ark.ap-southeast.bytepluses.com`。从渠道表单选择 **BytePlus ModelArk**，启用账号已开通的模型，并为每个模型配置价格或倍率。官方模型 ID 使用 BytePlus 自己的计费配置。两地资源的价格和额度分别管理。

## 给客户切换资源

1. 在「分组倍率」中创建客户专用分组，例如 `customer-a`。客户专用分组仅加入对应用户组的可用分组。保留为全站可用的分组会出现在其他客户的模型广场中。
2. 为每个资源池单独创建渠道，填写该池的推理 API Key、启用的模型和可用分组。客户通过自己的 New API Key 调用，令牌绑定相应分组，并可再限制到指定模型。专用资源的令牌选择明确分组。
3. 同一个客户从火山切到 BytePlus 时，给其分组启用 BytePlus 渠道，更新令牌模型权限和调用的模型 ID。直接使用旧队列接口的客户端，切换版本时对应修改队列路径前缀。新任务按当前渠道提交，已提交任务继续通过原任务地址查询。等旧任务完成后再下线旧渠道。
4. 同一地区更换上游账号时，新建渠道 ID，并把新资源对应的素材项目、素材组和推理端点一同切过去。每个客户分组、同一公开模型只保留一个首选资源池，避免审核期间切换到另一素材库。可以用白名单分组先试跑。已有素材留在原项目，需要时在新池重新登记并等待审核。

## BytePlus 官方自动素材调度

管理员先在 BytePlus 创建或者取得已授权的素材组，并确认该素材组与推理端点在同一项目。素材 API 使用 AK/SK，视频渠道使用同项目的 ModelArk API Key。按官方流程完成素材账号的授权及真人核验。

将下面的结构存入服务端配置文件，并用 `BYTEPLUS_ASSET_POOLS_FILE` 指定路径。第一层以已有 **New API 渠道 ID** 为键，第二层为客户令牌实际使用的分组。`credential_env_prefix` 对应两个服务端密钥环境变量 `<前缀>_ACCESS_KEY_ID`、`<前缀>_SECRET_ACCESS_KEY`，使用临时凭据时同时提供 `<前缀>_SESSION_TOKEN`。所有副本使用相同的资源池配置和任务数据库。

```json
{
  "17": {
    "customer-a": {
      "project_name": "customer-a-project",
      "asset_group_id": "group-example",
      "credential_env_prefix": "BYTEPLUS_CUSTOMER_A",
      "inference_endpoints": ["ep-example"],
      "source_hosts": ["media.example.com"]
    }
  }
}
```

渠道模型映射把客户使用的公开模型 ID 映射到这个项目的 `ep-…`。客户用视频请求中已有的 `metadata.content` 或 `images` 提供允许域名下的 HTTPS 素材。命中已配置的资源池后，网关在该项目的素材组登记媒体，按客户用户、渠道、分组、项目和来源复用登记记录，并等待上游审核变为 `Active` 再提交视频。上游 ID 由网关注入。

- 审核超出请求等待窗口时返回 `409 asset_review_pending`，带 `Retry-After`。原样重试会查询已有素材，尚未提交视频任务。
- 遇到 `asset_import_unconfirmed`，由管理员核对该项目的素材登记结果后再处理本地登记记录。网关避免在上游可能已收件时重复登记。
- `metadata.auto_create_assets: false` 可为单次请求关闭自动登记。BytePlus 官方渠道只接受网关内部注入的素材 ID。使用版本化的源文件 URL，保证同一 URL 指向同一素材。
- Modelink 两地的首帧和参考视频队列支持传 `auto_create_assets: true`，由上游登记并清理临时素材。长期复用走对应区域的素材组，使用同一项目和匹配的任务渠道。

官方参考：[BytePlus 创建素材](https://docs.byteplus.com/en/docs/modelark/create-asset-api)、[BytePlus 创建视频任务](https://docs.byteplus.com/en/docs/modelark/create-video-generation-task-api?redirect=1)、[Modelink 临时素材](https://docs.modelink.ai/models-capabilities/seedance-auto-create-assets)。

## Ravenzone 火山资源

在后台新建一个**豆包视频**渠道，Base URL 填 `https://api.ravenzone.cn`（也接受原配置中的 `/v1/`），渠道密钥填 Team 下的推理 API Key。模型使用对应的公开 `doubao-seedance-*` ID，加入客户自己的分组。客户端继续提交 `POST /v1/videos` 并用返回的本地任务 ID 查询。网关将请求发往火山兼容路径 `/v1/api/v3/contents/generations/tasks`。

素材库使用同一渠道的 Bearer API Key。运营配置前，通过素材库的 `ListAssetGroups` 确认该 Key 已有的素材组；需要独立上游素材库的客户使用单独的 Team Key 和渠道。把下面的资源池配置存入服务端文件，并用 `RAVENZONE_ASSET_POOLS_FILE` 指定路径。外层键为渠道 ID，内层键为客户分组。该渠道使用模型名作为 `inference_endpoints` 条目。

```json
{
  "36": {
    "customer-cn": {
      "project_name": "default",
      "asset_group_id": "group-example",
      "inference_endpoints": ["doubao-seedance-2-5-260628"],
      "source_hosts": ["media.example.com"]
    }
  }
}
```

网关向 `https://assets.ravenzone.cn/` 提交素材、等待 `Active` 并复用登记结果。真人分组按该资源的活体认证流程授权后使用。切换资源时创建新渠道，并为目标分组更新资源配置，保留原渠道供在途任务查询。

参考：[视频提交](https://video-gen-api.apifox.cn/524547956e0)、[素材创建](https://video-gen-api.apifox.cn/523962047e0)、[查询素材分组](https://video-gen-api.apifox.cn/523962043e0)。

## 统一视频接口上的 Modelink 资源

在 Modelink 渠道中同时配置**客户分组**和**公开模型 ID**，例如火山版 `doubao-seedance-2-5-260628` 或 BytePlus 版 `dreamina-seedance-2-5-260628`。支持 Seedance 2.0、Fast、Mini 以及 Seedance 2.5、Flash 两地型号。该渠道会自动选择对应的区域队列，模型映射可以留空。

客户端继续使用 `POST /v1/videos`（或 `POST /v1/video/generations`）提交 JSON，并用本地任务 ID 查询。以下请求适用于已开通的官方资源或 Modelink 资源：

```json
{
  "model": "dreamina-seedance-2-5-260628",
  "prompt": "一个固定机位的海边镜头",
  "seconds": "6",
  "metadata": {
    "resolution": "720p",
    "ratio": "16:9",
    "generate_audio": false
  }
}
```

使用单张 `image`、多张 `images` 或带媒体类型和角色的 `metadata.content` 提供 HTTPS 素材。Modelink 将首尾帧和参考素材分别提交到对应队列，并默认启用临时素材登记。统一入口对 Modelink 渠道使用公开模型配置的固定按次价格，按现有火山档位规则应用相同倍率。需要在两类资源间切换的客户，在同一个公开模型 ID 下配置固定价格；已有 `/modelink/queue` 调用仍使用对应队列模型的按秒价格。

同一版本切换资源时，管理员调整分组允许的渠道及其优先级，客户沿用原 API Key、模型 ID 和调用路径。切换火山与 BytePlus **版本**时，客户改用对应的公开模型 ID。旧任务继续通过创建它的渠道查询。

## Ark 兼容视频接口与统一素材库

| 方法和路径 | 功能 |
| --- | --- |
| `POST /api/v3/contents/generations/tasks` | 提交 Seedance Ark JSON，返回本地 `id` |
| `GET /api/v3/contents/generations/tasks/{task_id}` | 查询 Ark 任务状态和成片地址，返回上游已报告的用量 |
| `POST /v1/assets` | 用 HTTPS 地址登记素材，返回 `asset://ast_…` |
| `GET /v1/assets` | 查询当前客户的素材列表，可选 `group_id` 和 `offset` |
| `GET /v1/assets/{asset_id}` | 查询当前客户的单个素材 |
| `DELETE /v1/assets/{asset_id}` | 删除本地登记并撤销后续引用 |
| `POST /ark/assets?Action=…&Version=2024-01-01` | 使用 Ark 风格的字段和响应信封访问同一素材库 |

所有入口使用网关的 Bearer API Key。视频 SDK 的 Base URL 使用网关的 `/api/v3`，请求用 Ark 的 `model` 和 `content`，本版接受 `duration`、`ratio`、`resolution`、`generate_audio`、`auto_create_assets`。其他顶层参数返回 `400`。实际渠道由客户分组选取，与原有视频接口共用扣费和任务表。

登记素材示例：

```json
{"type":"image","name":"参考图","url":"https://media.example.com/shot-1.png"}
```

登记后的 `asset://ast_…` 可以放进原有接口的图片字段或 Ark `content[].image_url.url`，也支持对应的音频和视频类型。素材归属按客户账号验证，请求中的媒体类型必须匹配登记类型。换资源时，已配置的目标素材池会按需重新登记；使用 Modelink 时由上游处理临时素材。火山官方素材池使用相同的资源池配置结构，文件环境变量为 `VOLCENGINE_ASSET_POOLS_FILE`，签名地域为 `cn-beijing`，并在渠道中映射到同项目的 `ep-…`。源 URL 需持续可读，真人素材需要对应项目中的授权。

Ark 素材入口支持 `CreateAssetGroup`、`GetAssetGroup`、`ListAssetGroups`、`CreateAsset`、`GetAsset`、`ListAssets` 和 `DeleteAsset`，本地项目为 `default`。返回的 `Registered` 表示网关已记录来源，不代表供应商审核通过。客户可以直接引用本地 ID 提交视频，请求会按选中的资源处理审核；超出等待窗口按 `Retry-After` 重试。客户侧素材 Action 使用网关 Bearer 鉴权，需要为只支持 AK/SK 签名的客户端配置 HTTP 传输层。删除会撤销网关侧引用，已提交任务和上游素材按原资源的生命周期处理。

火山原厂参考：[素材创建](https://docs.volcengine.com/docs/ark/create-asset-api)。
