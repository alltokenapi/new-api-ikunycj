// 渠道类型与常量：与 new-api 主站前端 features/channels/constants.ts、lib/channel-type-config.ts 对齐。
// 仅移植类型、显示顺序、默认值与提示文案，不含任何主站版权声明或推广链接。

export const CHANNEL_TYPES: Record<number, string> = {
  0: 'Unknown',
  1: 'OpenAI',
  2: 'MjProxy',
  3: 'Azure',
  4: 'Ollama',
  5: 'MjProxyPlus',
  7: 'OhMyGPT',
  8: 'Custom',
  14: 'Anthropic',
  15: 'Baidu',
  16: 'Zhipu',
  17: 'Ali',
  18: 'Xunfei',
  19: '360',
  20: 'OpenRouter',
  22: 'FastGPT',
  23: 'Tencent',
  24: 'Gemini',
  25: 'Moonshot',
  26: 'Zhipu V4',
  27: 'Perplexity',
  31: 'LingYiWanWu',
  33: 'AWS',
  34: 'Cohere',
  35: 'MiniMax',
  36: 'SunoAPI',
  37: 'Dify',
  38: 'Jina',
  39: 'Cloudflare',
  40: 'SiliconFlow',
  41: 'Vertex AI',
  42: 'Mistral',
  43: 'DeepSeek',
  44: 'MokaAI',
  45: 'VolcEngine',
  46: 'Baidu V2',
  47: 'Xinference',
  48: 'xAI',
  49: 'Coze',
  50: 'Kling',
  51: 'Jimeng',
  52: 'Vidu',
  53: 'Submodel',
  54: 'DoubaoVideo',
  55: 'Sora',
  56: 'Replicate',
  57: 'ChatGPT Subscription (Codex)',
  58: 'Advanced Custom',
}

const CHANNEL_TYPE_DISPLAY_ORDER: number[] = [
  1, 14, 33, 24, 43, 3, 41, 48, 58, 42, 34, 20, 4, 40, 27, 25, 17, 26, 15, 46,
  23, 18, 45, 31, 35, 49, 19, 47, 37, 38, 39, 11, 8, 57, 22, 21, 44, 2, 5, 36,
  50, 51, 52, 53, 54, 55, 56,
]

export interface ChannelTypeOption {
  value: number
  label: string
}

export const CHANNEL_TYPE_OPTIONS: ChannelTypeOption[] = (() => {
  const ordered: ChannelTypeOption[] = []
  const seen = new Set<number>()
  for (const id of CHANNEL_TYPE_DISPLAY_ORDER) {
    const label = CHANNEL_TYPES[id]
    if (label) {
      ordered.push({ value: id, label })
      seen.add(id)
    }
  }
  for (const [key, label] of Object.entries(CHANNEL_TYPES)) {
    const id = Number(key)
    if (id !== 0 && !seen.has(id)) {
      ordered.push({ value: id, label })
    }
  }
  return ordered
})()

export function channelTypeLabel(t: number): string {
  return CHANNEL_TYPES[t] ?? `类型 ${t}`
}

// ============================================================================
// 渠道状态（与主站 CHANNEL_STATUS 对齐）
// ============================================================================

export const CHANNEL_STATUS = {
  UNKNOWN: 0,
  ENABLED: 1,
  MANUAL_DISABLED: 2,
  AUTO_DISABLED: 3,
} as const

// ============================================================================
// 多 key
// ============================================================================

export const MULTI_KEY_MODES = [
  { value: 'random', label: 'Random（随机）' },
  { value: 'polling', label: 'Polling（轮询，需要主站 Redis）' },
] as const

export const ADD_MODE_OPTIONS = [
  { value: 'single', label: 'Single Key（单 key）' },
  { value: 'batch', label: 'Batch Add（每行一个 key，批量创建多个渠道）' },
  { value: 'multi_to_single', label: 'Multi-Key Mode（多个 key 合并为一个渠道）' },
] as const

export type AddMode = (typeof ADD_MODE_OPTIONS)[number]['value']

// ============================================================================
// 字段提示
// ============================================================================

export const FIELD_PLACEHOLDERS = {
  NAME: '例如：OpenAI GPT-4 Production',
  BASE_URL: '留空使用默认地址',
  KEY: 'API Key（批量模式下每行一个）',
  MODELS: '逗号分隔的模型名，例如 gpt-4o,gpt-4o-mini',
  GROUP: '可访问该渠道的用户分组，逗号分隔',
  MODEL_MAPPING: '{"request_model": "actual_model"}',
  TEST_MODEL: '用于测试连通性的模型',
  TAG: '可选，用于分组渠道',
  REMARK: '可选备注',
  PARAM_OVERRIDE: '{"temperature": 0.7}',
  HEADER_OVERRIDE: '{"X-Custom-Header": "value"}',
  STATUS_CODE_MAPPING: '{"400": "500"}',
} as const

// ============================================================================
// 类型专属配置（与主站 channel-type-config.ts 对齐）
// ============================================================================

export interface ChannelTypeConfig {
  id: number
  name: string
  defaultBaseUrl?: string
  requiresOrganization?: boolean
  requiresRegion?: boolean
  hints?: {
    baseUrl?: string
    key?: string
    models?: string
    other?: string
  }
}

export const CHANNEL_TYPE_CONFIGS: Record<number, ChannelTypeConfig> = {
  1: {
    id: 1,
    name: CHANNEL_TYPES[1],
    defaultBaseUrl: 'https://api.openai.com',
    requiresOrganization: true,
    hints: {
      baseUrl: '默认：https://api.openai.com',
      key: '格式：sk-...',
      models: 'gpt-4,gpt-4-turbo,gpt-3.5-turbo',
    },
  },
  3: {
    id: 3,
    name: CHANNEL_TYPES[3],
    requiresRegion: true,
    hints: {
      baseUrl: 'Azure OpenAI Endpoint',
      key: 'Azure API Key',
      models: 'Deployment 名称',
    },
  },
  14: {
    id: 14,
    name: CHANNEL_TYPES[14],
    defaultBaseUrl: 'https://api.anthropic.com',
    hints: {
      key: '格式：sk-ant-...',
      models: 'claude-3-opus,claude-3-sonnet,claude-3-haiku',
    },
  },
  24: {
    id: 24,
    name: CHANNEL_TYPES[24],
    hints: {
      key: 'Google API Key',
      models: 'gemini-pro,gemini-pro-vision',
    },
  },
  41: {
    id: 41,
    name: CHANNEL_TYPES[41],
    requiresRegion: true,
    hints: {
      key: 'Service account JSON 或 API key',
      models: 'gemini-pro,gemini-1.5-pro',
      other: '部署地区：{"default": "us-central1"}',
    },
  },
  43: {
    id: 43,
    name: CHANNEL_TYPES[43],
    defaultBaseUrl: 'https://api.deepseek.com',
    hints: {
      key: 'DeepSeek API Key',
      models: 'deepseek-chat,deepseek-coder',
    },
  },
  20: {
    id: 20,
    name: CHANNEL_TYPES[20],
    defaultBaseUrl: 'https://openrouter.ai/api',
    hints: {
      key: 'OpenRouter API Key',
      models: '使用 OpenRouter 的模型 ID',
    },
  },
  56: {
    id: 56,
    name: CHANNEL_TYPES[56],
    defaultBaseUrl: 'https://api.replicate.com',
    hints: {
      key: 'Replicate API Token',
      models: 'Replicate 模型 ID',
      baseUrl: '默认：https://api.replicate.com',
    },
  },
  58: {
    id: 58,
    name: CHANNEL_TYPES[58],
    hints: {
      baseUrl: '兜底 Base URL',
      key: '供路由 auth 模板使用',
      models: '该渠道对外暴露的模型',
    },
  },
}

export function getChannelTypeConfig(type: number): ChannelTypeConfig {
  return CHANNEL_TYPE_CONFIGS[type] || { id: type, name: CHANNEL_TYPES[type] || 'Unknown' }
}

export function getDefaultBaseUrl(type: number): string {
  return CHANNEL_TYPE_CONFIGS[type]?.defaultBaseUrl || ''
}

export const MODEL_FETCHABLE_TYPES = new Set([
  1, 4, 14, 17, 20, 23, 24, 25, 26, 27, 31, 34, 35, 40, 42, 43, 47, 48,
])

export const TYPE_TO_KEY_PROMPT: Record<number, string> = {
  15: '格式：APIKey|SecretKey',
  18: '格式：APPID|APISecret|APIKey',
  22: '格式：APIKey-AppId，例如 fastgpt-0sp2gtvfdgyi4k30jwlgwf1i-64f335d84283f05518e9e041',
  23: '格式：AppId|SecretId|SecretKey',
  33: '格式：Ak|Sk|Region',
  50: '格式：AccessKey|SecretKey（若上游是 New API 可只填 ApiKey）',
  51: '格式：Access Key ID|Secret Access Key',
  57: '粘贴 Codex OAuth JSON 凭证（access_token / refresh_token / account_id）',
}

export const CHANNEL_TYPE_WARNINGS: Record<number, string> = {
  3: '2025-05-10 之后创建的渠道，部署模型名无需去掉 "."',
  8: '若对接的是 One API / New API 中转项目，请使用 OpenAI 类型，除非你明确知道自己在做什么',
  37: 'Dify 渠道只支持 chatflow 和 agent，agent 不支持图片',
}

// 仅 hub 连通性测试使用：不支持自动测试的类型（与主站 controller/channel-test.go 一致）
export const UNTESTABLE_TYPES = new Set([2, 5, 36, 50, 51, 52, 54])

export const ENDPOINT_TYPES: { value: string; label: string }[] = [
  { value: '', label: '自动判定' },
  { value: 'openai', label: 'openai (chat/completions)' },
  { value: 'openai_response', label: 'openai_response (/v1/responses)' },
  { value: 'openai_response_compact', label: 'openai_response_compact' },
  { value: 'embeddings', label: 'embeddings' },
  { value: 'image_generation', label: 'image_generation' },
  { value: 'jina_rerank', label: 'jina_rerank' },
  { value: 'anthropic', label: 'anthropic' },
  { value: 'gemini', label: 'gemini' },
]

// 兼容旧引用
export const CHANNEL_TYPES_LEGACY = CHANNEL_TYPE_OPTIONS
