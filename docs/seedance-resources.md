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
3. 同一个客户从火山切到 BytePlus 时，给其分组启用 BytePlus 渠道，更新令牌模型权限和调用的模型 ID。Modelink 的切换对应修改队列路径前缀。新任务按当前渠道提交，已提交任务继续通过原任务地址查询。等旧任务完成后再下线旧渠道。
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
