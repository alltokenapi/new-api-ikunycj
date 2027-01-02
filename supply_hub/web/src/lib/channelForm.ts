// 渠道表单逻辑：与 new-api 主站前端 features/channels/lib/channel-form.ts、
// lib/advanced-custom.ts 对齐（仅移植业务逻辑，不含主站版权声明）。
import {
  CHANNEL_STATUS,
  MODEL_FETCHABLE_TYPES,
} from './channelTypes'
import type { Channel } from './types'

// ============================================================================
// Advanced Custom（类型 58）
// ============================================================================

export const CHANNEL_TYPE_ADVANCED_CUSTOM = 58

export type AdvancedCustomConverter =
  | 'none'
  | 'anthropic_messages_to_openai_chat_completions'
  | 'openai_chat_completions_to_anthropic_messages'
  | 'openai_chat_completions_to_openai_responses'
  | 'openai_responses_to_openai_chat_completions'
  | 'openai_responses_to_gemini_generate_content'
  | 'gemini_generate_content_to_openai_chat_completions'
  | 'openai_chat_completions_to_gemini_generate_content'

export type AdvancedCustomAuthType = 'none' | 'header' | 'query'

export interface AdvancedCustomRouteAuth {
  type: AdvancedCustomAuthType
  name?: string
  value?: string
}

export interface AdvancedCustomRoute {
  incoming_path: string
  upstream_path: string
  converter?: AdvancedCustomConverter
  models?: string[]
  auth?: AdvancedCustomRouteAuth
}

export interface AdvancedCustomConfig {
  advanced_routes?: AdvancedCustomRoute[]
}

export const ADVANCED_CUSTOM_CONVERTER_OPTIONS: Array<{
  value: AdvancedCustomConverter
  label: string
}> = [
  { value: 'none', label: 'Native forwarding（原生转发）' },
  { value: 'anthropic_messages_to_openai_chat_completions', label: 'Anthropic Messages → OpenAI Chat' },
  { value: 'openai_chat_completions_to_anthropic_messages', label: 'OpenAI Chat → Anthropic Messages' },
  { value: 'openai_chat_completions_to_openai_responses', label: 'OpenAI Chat → OpenAI Responses' },
  { value: 'openai_responses_to_openai_chat_completions', label: 'OpenAI Responses → OpenAI Chat' },
  { value: 'openai_responses_to_gemini_generate_content', label: 'OpenAI Responses → Gemini Generate Content' },
  { value: 'gemini_generate_content_to_openai_chat_completions', label: 'Gemini Generate Content → OpenAI Chat' },
  { value: 'openai_chat_completions_to_gemini_generate_content', label: 'OpenAI Chat → Gemini Generate Content' },
]

export type AdvancedCustomAuthMode = 'default' | AdvancedCustomAuthType

export const ADVANCED_CUSTOM_AUTH_MODE_OPTIONS: Array<{
  value: AdvancedCustomAuthMode
  label: string
}> = [
  { value: 'default', label: 'Default Bearer（默认 Bearer）' },
  { value: 'none', label: 'No Auth（不鉴权）' },
  { value: 'header', label: 'Header（请求头）' },
  { value: 'query', label: 'Query（查询参数）' },
]

export const ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS: Array<{ value: string; label: string }> = [
  { value: '/v1/chat/completions', label: 'OpenAI Chat' },
  { value: '/v1/responses', label: 'OpenAI Responses' },
  { value: '/v1/responses/compact', label: 'OpenAI Responses Compact' },
  { value: '/v1/embeddings', label: 'OpenAI Embeddings' },
  { value: '/v1/images/generations', label: 'OpenAI Image Generations' },
  { value: '/v1/images/edits', label: 'OpenAI Image Edits' },
  { value: '/v1/completions', label: 'OpenAI Completions' },
  { value: '/v1/audio/speech', label: 'OpenAI Audio Speech' },
  { value: '/v1/audio/transcriptions', label: 'OpenAI Audio Transcriptions' },
  { value: '/v1/audio/translations', label: 'OpenAI Audio Translations' },
  { value: '/v1/rerank', label: 'OpenAI Rerank' },
  { value: '/v1/realtime', label: 'OpenAI Realtime' },
  { value: '/v1/messages', label: 'Claude Messages' },
  { value: '/v1beta/models/{model}:generateContent', label: 'Gemini Generate Content' },
  { value: '/v1beta/models/{model}:embedContent', label: 'Gemini Embed Content' },
  { value: '/v1beta/models/{model}:batchEmbedContents', label: 'Gemini Batch Embed Contents' },
]

export type AdvancedCustomTemplateOption = {
  value: string
  label: string
  config: AdvancedCustomConfig
}

export type AdvancedCustomValidationError = {
  message: string
  routeIndex?: number
}

export const ADVANCED_CUSTOM_MODEL_REGEX_PREFIX = 're:'

const openAIChatPath = '/v1/chat/completions'
const openAIResponsesPath = '/v1/responses'
const claudeMessagesPath = '/v1/messages'
const geminiGenerateContentPath = '/v1beta/models/{model}:generateContent'

const bearerHeaderAuth = (): AdvancedCustomRouteAuth => ({
  type: 'header',
  name: 'Authorization',
  value: 'Bearer {api_key}',
})
const apiKeyHeaderAuth = (): AdvancedCustomRouteAuth => ({
  type: 'header',
  name: 'x-api-key',
  value: '{api_key}',
})
const geminiQueryAuth = (): AdvancedCustomRouteAuth => ({
  type: 'query',
  name: 'key',
  value: '{api_key}',
})

export const ADVANCED_CUSTOM_TEMPLATE_OPTIONS: AdvancedCustomTemplateOption[] = [
  {
    value: 'official_openai_chat',
    label: 'Official OpenAI Chat',
    config: {
      advanced_routes: [
        { incoming_path: '/v1/chat/completions', upstream_path: '/v1/chat/completions', converter: 'none', auth: bearerHeaderAuth() },
      ],
    },
  },
  {
    value: 'official_openai_responses',
    label: 'Official OpenAI Responses',
    config: {
      advanced_routes: [
        { incoming_path: '/v1/responses', upstream_path: '/v1/responses', converter: 'none', auth: bearerHeaderAuth() },
      ],
    },
  },
  {
    value: 'official_openai_embeddings',
    label: 'Official OpenAI Embeddings',
    config: {
      advanced_routes: [
        { incoming_path: '/v1/embeddings', upstream_path: '/v1/embeddings', converter: 'none', auth: bearerHeaderAuth() },
      ],
    },
  },
  {
    value: 'official_openai_images',
    label: 'Official OpenAI Images',
    config: {
      advanced_routes: [
        { incoming_path: '/v1/images/generations', upstream_path: '/v1/images/generations', converter: 'none', auth: bearerHeaderAuth() },
        { incoming_path: '/v1/images/edits', upstream_path: '/v1/images/edits', converter: 'none', auth: bearerHeaderAuth() },
      ],
    },
  },
  {
    value: 'official_claude_messages',
    label: 'Official Claude Messages',
    config: {
      advanced_routes: [
        { incoming_path: '/v1/messages', upstream_path: '/v1/messages', converter: 'none', auth: apiKeyHeaderAuth() },
      ],
    },
  },
  {
    value: 'official_gemini_native',
    label: 'Official Gemini Native',
    config: {
      advanced_routes: [
        { incoming_path: '/v1beta/models/{model}:generateContent', upstream_path: '/v1beta/models/{model}:generateContent', converter: 'none', auth: geminiQueryAuth() },
        { incoming_path: '/v1beta/models/{model}:embedContent', upstream_path: '/v1beta/models/{model}:embedContent', converter: 'none', auth: geminiQueryAuth() },
        { incoming_path: '/v1beta/models/{model}:batchEmbedContents', upstream_path: '/v1beta/models/{model}:batchEmbedContents', converter: 'none', auth: geminiQueryAuth() },
      ],
    },
  },
  {
    value: 'official_gemini_from_openai_chat',
    label: 'Official Gemini from OpenAI Chat',
    config: {
      advanced_routes: [
        {
          incoming_path: '/v1/chat/completions',
          upstream_path: '/v1beta/models/{model}:generateContent',
          converter: 'openai_chat_completions_to_gemini_generate_content',
          auth: geminiQueryAuth(),
        },
      ],
    },
  },
]

export function cloneAdvancedCustomConfig(config: AdvancedCustomConfig): AdvancedCustomConfig {
  return JSON.parse(JSON.stringify(config)) as AdvancedCustomConfig
}

export function getAdvancedCustomTemplateConfig(templateKey: string): AdvancedCustomConfig {
  const template =
    ADVANCED_CUSTOM_TEMPLATE_OPTIONS.find((o) => o.value === templateKey) || ADVANCED_CUSTOM_TEMPLATE_OPTIONS[0]
  return cloneAdvancedCustomConfig(template.config)
}

export function createAdvancedCustomRoute(): AdvancedCustomRoute {
  return { incoming_path: openAIChatPath, upstream_path: openAIChatPath, converter: 'none' }
}

export function createAdvancedCustomConfig(): AdvancedCustomConfig {
  return { advanced_routes: [createAdvancedCustomRoute()] }
}

function getAdvancedCustomNativeAuth(incomingPath: string): AdvancedCustomRouteAuth {
  if (incomingPath === claudeMessagesPath) return apiKeyHeaderAuth()
  if (
    incomingPath.includes(':generateContent') ||
    incomingPath.includes(':streamGenerateContent') ||
    incomingPath.includes(':embedContent') ||
    incomingPath.includes(':batchEmbedContents')
  ) {
    return geminiQueryAuth()
  }
  return bearerHeaderAuth()
}

export function getDefaultAdvancedCustomIncomingPath(converter: AdvancedCustomConverter): string {
  return getAdvancedCustomIncomingPathOptions(converter)[0]?.value || '/v1/chat/completions'
}

export function getAdvancedCustomConverterDefaults(
  converter: AdvancedCustomConverter,
  incomingPath: string,
): { upstream_path: string; auth?: AdvancedCustomRouteAuth } {
  const normalizedIncomingPath = incomingPath.trim() || getDefaultAdvancedCustomIncomingPath(converter)
  if (converter === 'none') {
    return { upstream_path: normalizedIncomingPath, auth: getAdvancedCustomNativeAuth(normalizedIncomingPath) }
  }
  if (
    converter === 'anthropic_messages_to_openai_chat_completions' ||
    converter === 'gemini_generate_content_to_openai_chat_completions' ||
    converter === 'openai_responses_to_openai_chat_completions'
  ) {
    return { upstream_path: openAIChatPath, auth: bearerHeaderAuth() }
  }
  if (converter === 'openai_chat_completions_to_openai_responses') {
    return { upstream_path: openAIResponsesPath, auth: bearerHeaderAuth() }
  }
  if (converter === 'openai_chat_completions_to_anthropic_messages') {
    return { upstream_path: claudeMessagesPath, auth: apiKeyHeaderAuth() }
  }
  if (
    converter === 'openai_chat_completions_to_gemini_generate_content' ||
    converter === 'openai_responses_to_gemini_generate_content'
  ) {
    return { upstream_path: geminiGenerateContentPath, auth: geminiQueryAuth() }
  }
  return { upstream_path: normalizedIncomingPath || openAIChatPath, auth: getAdvancedCustomNativeAuth(normalizedIncomingPath) }
}

export function getAdvancedCustomIncomingPathOptions(converter: AdvancedCustomConverter) {
  return ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS.filter((o) => isConverterPathAllowed(o.value, converter))
}

export function getAdvancedCustomConverterOptions(incomingPath: string) {
  const normalized = incomingPath.trim()
  return ADVANCED_CUSTOM_CONVERTER_OPTIONS.filter(
    (o) => o.value === 'none' || isConverterPathAllowed(normalized, o.value),
  )
}

export function getAdvancedCustomIncomingPathLabel(value: string): string {
  return ADVANCED_CUSTOM_INCOMING_PATH_OPTIONS.find((o) => o.value === value)?.label || value
}

export function parseAdvancedCustomConfig(value: string | undefined): AdvancedCustomConfig | null {
  if (!value?.trim()) return null
  try {
    const parsed = JSON.parse(value)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null
    return normalizeAdvancedCustomConfig(parsed as AdvancedCustomConfig)
  } catch {
    return null
  }
}

export function stringifyAdvancedCustomConfig(config: AdvancedCustomConfig): string {
  return JSON.stringify(normalizeAdvancedCustomConfig(config), null, 2)
}

export function normalizeAdvancedCustomConfig(config: AdvancedCustomConfig): AdvancedCustomConfig {
  const routes = Array.isArray(config.advanced_routes) ? config.advanced_routes.map(normalizeAdvancedCustomRoute) : []
  return { advanced_routes: routes }
}

export function parseAdvancedCustomRouteModels(value: string): string[] {
  return [...new Set(value.split(',').map((m) => m.trim()).filter(Boolean))]
}

function normalizeAdvancedCustomRoute(route: AdvancedCustomRoute): AdvancedCustomRoute {
  const nextRoute: AdvancedCustomRoute = {
    incoming_path: route.incoming_path || '',
    upstream_path: (route.upstream_path || '').trim(),
    converter: route.converter || 'none',
  }
  const models = Array.isArray(route.models) ? route.models.map((m) => m.trim()).filter(Boolean) : []
  if (models.length > 0) nextRoute.models = models
  if (route.auth) {
    nextRoute.auth = { type: route.auth.type, name: route.auth.name || '', value: route.auth.value || '' }
  }
  return nextRoute
}

function isFullHttpURLOrAbsolutePath(value: string): boolean {
  if (value.startsWith('/')) return !value.startsWith('//')
  try {
    const parsed = new URL(value)
    return Boolean(parsed.host) && (parsed.protocol === 'http:' || parsed.protocol === 'https:')
  } catch {
    return false
  }
}

function isAdvancedCustomConverter(value: string): value is AdvancedCustomConverter {
  return ADVANCED_CUSTOM_CONVERTER_OPTIONS.some((o) => o.value === value)
}

function isConverterPathAllowed(incomingPath: string, converter: AdvancedCustomConverter): boolean {
  if (converter === 'none') return true
  if (converter === 'anthropic_messages_to_openai_chat_completions') return incomingPath === '/v1/messages'
  if (
    converter === 'openai_chat_completions_to_anthropic_messages' ||
    converter === 'openai_chat_completions_to_openai_responses' ||
    converter === 'openai_chat_completions_to_gemini_generate_content'
  ) {
    return incomingPath === '/v1/chat/completions'
  }
  if (
    converter === 'openai_responses_to_openai_chat_completions' ||
    converter === 'openai_responses_to_gemini_generate_content'
  ) {
    return incomingPath === '/v1/responses'
  }
  return incomingPath.includes(':generateContent') || incomingPath.includes(':streamGenerateContent')
}

function validateRouteAuth(auth: AdvancedCustomRouteAuth | undefined): string | null {
  if (!auth) return null
  if (auth.type === 'none') return null
  if (auth.type !== 'header' && auth.type !== 'query') return 'Auth 类型无效'
  if (!auth.name?.trim()) return 'Auth name 必填'
  if (!auth.value?.trim()) return 'Auth value 必填'
  return null
}

function validateAdvancedCustomRouteModels(
  routeIndex: number,
  incomingPath: string,
  models: string[],
  routeModelsByPath: Map<string, { catchAllIndex: number | null; models: Map<string, number> }>,
): AdvancedCustomValidationError | null {
  let state = routeModelsByPath.get(incomingPath)
  if (!state) {
    state = { catchAllIndex: null, models: new Map<string, number>() }
    routeModelsByPath.set(incomingPath, state)
  }
  if (models.length === 0) {
    if (state.catchAllIndex !== null) {
      return { routeIndex, message: '同一 incoming path 只允许一条兜底路由' }
    }
    state.catchAllIndex = routeIndex
    return null
  }
  if (state.catchAllIndex !== null) {
    return { routeIndex, message: '同一 incoming path 下兜底路由必须放在最后' }
  }
  const seenInRoute = new Set<string>()
  for (const model of models) {
    if (model.startsWith(ADVANCED_CUSTOM_MODEL_REGEX_PREFIX) && model.slice(ADVANCED_CUSTOM_MODEL_REGEX_PREFIX.length) === '') {
      return { routeIndex, message: '模型正则不能为空' }
    }
    if (seenInRoute.has(model)) {
      return { routeIndex, message: '路由内模型重复' }
    }
    seenInRoute.add(model)
    if (state.models.has(model)) {
      return { routeIndex, message: '同一 incoming path 下模型不能重复' }
    }
    state.models.set(model, routeIndex)
  }
  return null
}

export function validateAdvancedCustomConfig(config: AdvancedCustomConfig | null): AdvancedCustomValidationError | null {
  if (!config) return { message: 'Advanced custom 配置必填' }
  const normalized = normalizeAdvancedCustomConfig(config)
  const routes = normalized.advanced_routes || []
  if (routes.length === 0) return { message: 'Advanced custom 配置至少需要一条路由' }
  const routeModelsByPath = new Map<string, { catchAllIndex: number | null; models: Map<string, number> }>()
  for (let index = 0; index < routes.length; index += 1) {
    const route = routes[index]
    const incomingPath = route.incoming_path?.trim() || ''
    const upstreamPath = (route.upstream_path || '').trim()
    const converter = route.converter || 'none'
    const routeModels = Array.isArray(route.models) ? route.models.map((m) => m.trim()).filter(Boolean) : []
    if (!incomingPath) return { routeIndex: index, message: 'Incoming path 必填' }
    if (!incomingPath.startsWith('/')) return { routeIndex: index, message: 'Incoming path 必须以 / 开头' }
    if (incomingPath.includes('?')) return { routeIndex: index, message: 'Incoming path 不能包含查询串' }
    const modelsErr = validateAdvancedCustomRouteModels(index, incomingPath, routeModels, routeModelsByPath)
    if (modelsErr) return modelsErr
    if (!upstreamPath) return { routeIndex: index, message: 'Upstream path 必填' }
    if (!isFullHttpURLOrAbsolutePath(upstreamPath)) {
      return { routeIndex: index, message: 'Upstream path 必须是完整 URL 或以 / 开头的路径' }
    }
    if (!isAdvancedCustomConverter(converter)) return { routeIndex: index, message: 'Converter 未注册' }
    if (!isConverterPathAllowed(incomingPath, converter)) {
      return { routeIndex: index, message: 'Converter 与 incoming path 不匹配' }
    }
    const authErr = validateRouteAuth(route.auth)
    if (authErr) return { routeIndex: index, message: authErr }
  }
  return null
}

export function advancedCustomConfigUsesRelativeUpstreamPath(config: AdvancedCustomConfig | null): boolean {
  if (!config) return false
  const normalized = normalizeAdvancedCustomConfig(config)
  return (normalized.advanced_routes || []).some((route) => (route.upstream_path || '').trim().startsWith('/'))
}

export function getAdvancedCustomStats(value: string | undefined): {
  routeCount: number
  valid: boolean
  routeTypeLabels: string[]
} {
  const config = parseAdvancedCustomConfig(value)
  if (!config) return { routeCount: 0, valid: false, routeTypeLabels: [] }
  const normalized = normalizeAdvancedCustomConfig(config)
  const routes = normalized.advanced_routes || []
  const routeTypeLabels: string[] = []
  for (const route of routes) {
    const incoming = route.incoming_path?.trim() || ''
    if (!incoming) continue
    const label = getAdvancedCustomIncomingPathLabel(incoming)
    if (!routeTypeLabels.includes(label)) routeTypeLabels.push(label)
  }
  return {
    routeCount: routes.length,
    valid: validateAdvancedCustomConfig(normalized) === null,
    routeTypeLabels,
  }
}

export function getAdvancedCustomAuthMode(route: AdvancedCustomRoute): AdvancedCustomAuthMode {
  return route.auth?.type || 'default'
}

export function buildAdvancedCustomAuth(
  mode: AdvancedCustomAuthMode,
  previousAuth: AdvancedCustomRouteAuth | undefined,
): AdvancedCustomRouteAuth | undefined {
  if (mode === 'default') return undefined
  if (mode === 'none') return { type: 'none' }
  if (mode === 'header') {
    return {
      type: 'header',
      name: previousAuth?.name || 'Authorization',
      value: previousAuth?.value || 'Bearer {api_key}',
    }
  }
  return { type: 'query', name: previousAuth?.name || 'api_key', value: previousAuth?.value || '{api_key}' }
}

// ============================================================================
// 表单值与校验（对齐 channel-form.ts）
// ============================================================================

export interface ChannelFormValues {
  name: string
  type: number
  base_url: string
  key: string
  openai_organization: string
  models: string
  group: string[] // 表单内部用数组，提交时 join(',')
  model_mapping: string
  priority: number
  weight: number
  test_model: string
  auto_ban: number
  status: number
  status_code_mapping: string
  tag: string
  remark: string
  setting: string
  param_override: string
  header_override: string
  settings: string
  other: string
  // 多 key 选项（不直接提交给后端）
  multi_key_mode: 'single' | 'batch' | 'multi_to_single'
  multi_key_type: 'random' | 'polling'
  batch_add_set_key_prefix_2_name: boolean
  key_mode: 'append' | 'replace'
  // 渠道额外设置（写入 setting JSON）
  force_format: boolean
  thinking_to_content: boolean
  proxy: string
  pass_through_body_enabled: boolean
  system_prompt: string
  system_prompt_override: boolean
  // 类型专属设置（写入 settings JSON）
  is_enterprise_account: boolean
  vertex_key_type: 'json' | 'api_key'
  aws_key_type: 'ak_sk' | 'api_key'
  azure_responses_version: string
  // 字段透传开关
  allow_service_tier: boolean
  disable_store: boolean
  allow_safety_identifier: boolean
  allow_include_obfuscation: boolean
  allow_inference_geo: boolean
  allow_speed: boolean
  claude_beta_query: boolean
  disable_task_polling_sleep: boolean
  // 上游模型检测
  upstream_model_update_check_enabled: boolean
  upstream_model_update_auto_sync_enabled: boolean
  upstream_model_update_ignored_models: string
  advanced_custom: string
}

export const CHANNEL_FORM_DEFAULT_VALUES: ChannelFormValues = {
  name: '',
  type: 1,
  base_url: '',
  key: '',
  openai_organization: '',
  models: '',
  group: ['default'],
  model_mapping: '',
  priority: 0,
  weight: 0,
  test_model: '',
  auto_ban: 1,
  status: CHANNEL_STATUS.ENABLED,
  status_code_mapping: '',
  tag: '',
  remark: '',
  setting: '',
  param_override: '',
  header_override: '',
  settings: '{}',
  other: '',
  multi_key_mode: 'single',
  multi_key_type: 'random',
  batch_add_set_key_prefix_2_name: false,
  key_mode: 'append',
  force_format: false,
  thinking_to_content: false,
  proxy: '',
  pass_through_body_enabled: false,
  system_prompt: '',
  system_prompt_override: false,
  is_enterprise_account: false,
  vertex_key_type: 'json',
  aws_key_type: 'ak_sk',
  azure_responses_version: '',
  allow_service_tier: false,
  disable_store: false,
  allow_safety_identifier: false,
  allow_include_obfuscation: false,
  allow_inference_geo: false,
  allow_speed: false,
  claude_beta_query: false,
  disable_task_polling_sleep: false,
  upstream_model_update_check_enabled: false,
  upstream_model_update_auto_sync_enabled: false,
  upstream_model_update_ignored_models: '',
  advanced_custom: '',
}

export function parseGroups(groups: string): string[] {
  if (!groups) return []
  return groups.split(',').map((g) => g.trim()).filter((g) => g.length > 0)
}

export function transformChannelToFormDefaults(channel: Channel): ChannelFormValues {
  let extraSettings = {
    force_format: false,
    thinking_to_content: false,
    proxy: '',
    pass_through_body_enabled: false,
    system_prompt: '',
    system_prompt_override: false,
  }
  if (channel.setting) {
    try {
      const parsed = JSON.parse(channel.setting)
      extraSettings = {
        force_format: parsed.force_format || false,
        thinking_to_content: parsed.thinking_to_content || false,
        proxy: parsed.proxy || '',
        pass_through_body_enabled: parsed.pass_through_body_enabled || false,
        system_prompt: parsed.system_prompt || '',
        system_prompt_override: parsed.system_prompt_override || false,
      }
    } catch {
      /* ignore */
    }
  }
  let vertexKeyType: 'json' | 'api_key' = 'json'
  let azureResponsesVersion = ''
  let isEnterpriseAccount = false
  let awsKeyType: 'ak_sk' | 'api_key' = 'ak_sk'
  let allowServiceTier = false
  let disableStore = false
  let allowSafetyIdentifier = false
  let allowIncludeObfuscation = false
  let allowInferenceGeo = false
  let allowSpeed = false
  let claudeBetaQuery = false
  let disableTaskPollingSleep = false
  let upstreamModelUpdateCheckEnabled = false
  let upstreamModelUpdateAutoSyncEnabled = false
  let upstreamModelUpdateIgnoredModels = ''
  let advancedCustom = ''
  if (channel.settings) {
    try {
      const parsed = JSON.parse(channel.settings)
      vertexKeyType = parsed.vertex_key_type || 'json'
      azureResponsesVersion = parsed.azure_responses_version || ''
      isEnterpriseAccount = parsed.openrouter_enterprise === true
      awsKeyType = parsed.aws_key_type || 'ak_sk'
      allowServiceTier = parsed.allow_service_tier === true
      disableStore = parsed.disable_store === true
      allowSafetyIdentifier = parsed.allow_safety_identifier === true
      allowIncludeObfuscation = parsed.allow_include_obfuscation === true
      allowInferenceGeo = parsed.allow_inference_geo === true
      allowSpeed = parsed.allow_speed === true
      claudeBetaQuery = parsed.claude_beta_query === true
      disableTaskPollingSleep = parsed.disable_task_polling_sleep === true
      upstreamModelUpdateCheckEnabled = parsed.upstream_model_update_check_enabled === true
      upstreamModelUpdateAutoSyncEnabled = parsed.upstream_model_update_auto_sync_enabled === true
      upstreamModelUpdateIgnoredModels = Array.isArray(parsed.upstream_model_update_ignored_models)
        ? parsed.upstream_model_update_ignored_models.join(',')
        : ''
      if (parsed.advanced_custom) {
        advancedCustom = stringifyAdvancedCustomConfig(parsed.advanced_custom)
      }
    } catch {
      /* ignore */
    }
  }
  return {
    ...CHANNEL_FORM_DEFAULT_VALUES,
    name: channel.name || '',
    type: channel.type,
    base_url: channel.base_url || '',
    key: '', // 永远不回填 key
    openai_organization: channel.openai_organization || '',
    models: channel.models || '',
    group: parseGroups(channel.group || 'default'),
    model_mapping: channel.model_mapping || '',
    priority: channel.priority || 0,
    weight: channel.weight || 0,
    test_model: channel.test_model || '',
    auto_ban: channel.auto_ban ?? 1,
    status: channel.remote_channel_id > 0 ? 1 : CHANNEL_STATUS.ENABLED,
    status_code_mapping: channel.status_code_mapping || '',
    tag: channel.tag || '',
    remark: channel.remark || '',
    setting: channel.setting || '',
    param_override: channel.param_override || '',
    header_override: channel.header_override || '',
    settings: channel.settings || '{}',
    other: channel.other || '',
    multi_key_mode: 'single',
    multi_key_type: channel.multi_key_strategy === 'polling' ? 'polling' : 'random',
    key_mode: 'append',
    ...extraSettings,
    is_enterprise_account: isEnterpriseAccount,
    vertex_key_type: vertexKeyType,
    aws_key_type: awsKeyType,
    azure_responses_version: azureResponsesVersion,
    allow_service_tier: allowServiceTier,
    disable_store: disableStore,
    allow_safety_identifier: allowSafetyIdentifier,
    allow_include_obfuscation: allowIncludeObfuscation,
    allow_inference_geo: allowInferenceGeo,
    allow_speed: allowSpeed,
    claude_beta_query: claudeBetaQuery,
    disable_task_polling_sleep: disableTaskPollingSleep,
    upstream_model_update_check_enabled: upstreamModelUpdateCheckEnabled,
    upstream_model_update_auto_sync_enabled: upstreamModelUpdateAutoSyncEnabled,
    upstream_model_update_ignored_models: upstreamModelUpdateIgnoredModels,
    advanced_custom: advancedCustom,
  }
}

export function buildSettingJSON(formData: ChannelFormValues): string {
  return JSON.stringify({
    force_format: formData.force_format || false,
    thinking_to_content: formData.thinking_to_content || false,
    proxy: formData.proxy || '',
    pass_through_body_enabled: formData.pass_through_body_enabled || false,
    system_prompt: formData.system_prompt || '',
    system_prompt_override: formData.system_prompt_override || false,
  })
}

export function buildSettingsJSON(formData: ChannelFormValues): string {
  let settingsObj: Record<string, unknown> = {}
  if (formData.settings && formData.settings !== '{}') {
    try {
      settingsObj = JSON.parse(formData.settings)
    } catch {
      /* ignore */
    }
  }
  if (formData.type === 41) {
    settingsObj.vertex_key_type = formData.vertex_key_type || 'json'
  } else if ('vertex_key_type' in settingsObj) {
    delete settingsObj.vertex_key_type
  }
  if (formData.type === 3 && formData.azure_responses_version) {
    settingsObj.azure_responses_version = formData.azure_responses_version
  } else if ('azure_responses_version' in settingsObj) {
    delete settingsObj.azure_responses_version
  }
  if (formData.type === 20) {
    settingsObj.openrouter_enterprise = formData.is_enterprise_account === true
  } else if ('openrouter_enterprise' in settingsObj) {
    delete settingsObj.openrouter_enterprise
  }
  if (formData.type === 33) {
    settingsObj.aws_key_type = formData.aws_key_type || 'ak_sk'
  } else if ('aws_key_type' in settingsObj) {
    delete settingsObj.aws_key_type
  }
  if (formData.type === 1 || formData.type === 14 || formData.type === 57) {
    settingsObj.allow_service_tier = formData.allow_service_tier === true
  } else if ('allow_service_tier' in settingsObj) {
    delete settingsObj.allow_service_tier
  }
  if (formData.type === 1 || formData.type === 57) {
    settingsObj.disable_store = formData.disable_store === true
    settingsObj.allow_safety_identifier = formData.allow_safety_identifier === true
    settingsObj.allow_include_obfuscation = formData.allow_include_obfuscation === true
    settingsObj.allow_inference_geo = formData.allow_inference_geo === true
  } else {
    if ('disable_store' in settingsObj) delete settingsObj.disable_store
    if ('allow_safety_identifier' in settingsObj) delete settingsObj.allow_safety_identifier
    if ('allow_include_obfuscation' in settingsObj) delete settingsObj.allow_include_obfuscation
    if (formData.type !== 14 && 'allow_inference_geo' in settingsObj) delete settingsObj.allow_inference_geo
  }
  if (formData.type === 14) {
    settingsObj.allow_inference_geo = formData.allow_inference_geo === true
    settingsObj.allow_speed = formData.allow_speed === true
    settingsObj.claude_beta_query = formData.claude_beta_query === true
  } else {
    if ('allow_speed' in settingsObj) delete settingsObj.allow_speed
    if ('claude_beta_query' in settingsObj) delete settingsObj.claude_beta_query
  }
  settingsObj.disable_task_polling_sleep = formData.disable_task_polling_sleep === true
  if (MODEL_FETCHABLE_TYPES.has(formData.type)) {
    settingsObj.upstream_model_update_check_enabled = formData.upstream_model_update_check_enabled === true
    settingsObj.upstream_model_update_auto_sync_enabled =
      settingsObj.upstream_model_update_check_enabled === true && formData.upstream_model_update_auto_sync_enabled === true
    settingsObj.upstream_model_update_ignored_models = Array.from(
      new Set(
        String(formData.upstream_model_update_ignored_models || '')
          .split(',')
          .map((m) => m.trim())
          .filter(Boolean),
      ),
    )
    if (
      !Array.isArray(settingsObj.upstream_model_update_last_detected_models) ||
      settingsObj.upstream_model_update_check_enabled !== true
    ) {
      settingsObj.upstream_model_update_last_detected_models = []
    }
    if (typeof settingsObj.upstream_model_update_last_check_time !== 'number') {
      settingsObj.upstream_model_update_last_check_time = 0
    }
  }
  if (formData.type === CHANNEL_TYPE_ADVANCED_CUSTOM) {
    const advancedCustomConfig = parseAdvancedCustomConfig(formData.advanced_custom)
    if (advancedCustomConfig) {
      settingsObj.advanced_custom = advancedCustomConfig
    }
  } else if ('advanced_custom' in settingsObj) {
    delete settingsObj.advanced_custom
  }
  return JSON.stringify(settingsObj)
}

function normalizeBaseUrl(value: string | undefined): string {
  return String(value || '')
    .trim()
    .replace(/\/+$/, '')
}

// ============================================================================
// 校验（对齐 zod schema + superRefine + 后端 validateChannel 规则）
// ============================================================================

function parseOptionalJson(value: string | undefined): unknown {
  if (!value?.trim()) return undefined
  return JSON.parse(value)
}

function isJsonObjectValue(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isOptionalJsonObject(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    return parsed === undefined || isJsonObjectValue(parsed)
  } catch {
    return false
  }
}

function isOptionalModelMapping(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    if (parsed === undefined) return true
    if (!isJsonObjectValue(parsed)) return false
    return Object.values(parsed).every((item) => typeof item === 'string')
  } catch {
    return false
  }
}

function isOptionalStatusCodeMapping(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    if (parsed === undefined) return true
    if (!isJsonObjectValue(parsed)) return false
    return Object.entries(parsed).every(([from, to]) => {
      const fromCode = Number(from)
      const toCode = Number(to)
      return (
        Number.isInteger(fromCode) &&
        Number.isInteger(toCode) &&
        fromCode >= 100 &&
        fromCode <= 599 &&
        toCode >= 100 &&
        toCode <= 599
      )
    })
  } catch {
    return false
  }
}

function isCodexCredential(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    if (parsed === undefined) return true
    return (
      isJsonObjectValue(parsed) &&
      typeof parsed.access_token === 'string' &&
      parsed.access_token.trim().length > 0 &&
      typeof parsed.account_id === 'string' &&
      parsed.account_id.trim().length > 0
    )
  } catch {
    return false
  }
}

function isVertexJsonKey(value: string | undefined): boolean {
  try {
    const parsed = parseOptionalJson(value)
    if (parsed === undefined) return true
    if (Array.isArray(parsed)) return parsed.every((item) => isJsonObjectValue(item))
    return isJsonObjectValue(parsed)
  } catch {
    return false
  }
}

export function isMultiKeyModeSupported(channelType: number, vertexKeyType: string): boolean {
  if (channelType === 57) return false
  if (channelType === 41 && vertexKeyType === 'api_key') return false
  return true
}

export interface FormValidationError {
  field: string
  message: string
}

/**
 * 校验表单。isEdit 时 key 可留空；新建时必须填写 key。
 */
export function validateChannelForm(data: ChannelFormValues, isEdit: boolean): FormValidationError | null {
  const err = (field: string, message: string): FormValidationError => ({ field, message })
  if (!data.name.trim()) return err('name', '渠道名称必填')
  if (!data.models.trim()) return err('models', '模型列表必填')
  if (!isEdit && !data.key.trim()) return err('key', 'API Key 必填')
  if (!isEdit && (data.multi_key_mode === 'batch' || data.multi_key_mode === 'multi_to_single')) {
    if (!data.key.trim()) return err('key', 'API Key 必填')
  }
  if (data.group.length === 0) return err('group', '分组必填')
  if (data.remark.length > 255) return err('remark', '备注不能超过 255 个字符')
  if (!isOptionalJsonObject(data.setting)) return err('setting', 'setting 必须是合法的 JSON 对象')
  if (!isOptionalJsonObject(data.param_override)) return err('param_override', 'param_override 必须是合法的 JSON 对象')
  if (!isOptionalJsonObject(data.header_override)) return err('header_override', 'header_override 必须是合法的 JSON 对象')
  if (!isOptionalJsonObject(data.settings)) return err('settings', 'settings 必须是合法的 JSON 对象')
  if (!isOptionalModelMapping(data.model_mapping)) {
    return err('model_mapping', 'model_mapping 必须是值为字符串的 JSON 对象')
  }
  if (!isOptionalStatusCodeMapping(data.status_code_mapping)) {
    return err('status_code_mapping', 'status_code_mapping 必须是 100-599 的 HTTP 状态码映射')
  }
  if ([3, 8, 36, 45].includes(data.type) && !data.base_url.trim()) {
    return err('base_url', '该渠道类型的 Base URL 必填')
  }
  if (data.type === CHANNEL_TYPE_ADVANCED_CUSTOM) {
    const cfg = parseAdvancedCustomConfig(data.advanced_custom)
    const advancedErr = validateAdvancedCustomConfig(cfg)
    if (advancedErr) return err('advanced_custom', advancedErr.message)
    if (advancedCustomConfigUsesRelativeUpstreamPath(cfg) && !data.base_url.trim()) {
      return err('base_url', 'Advanced Custom 路由使用相对 upstream path 时 Base URL 必填')
    }
  }
  if ([3, 18, 21, 39, 41, 49].includes(data.type) && !data.other.trim()) {
    return err('other', '该渠道类型需要填写附加配置（other）')
  }
  if (data.type === 41) {
    let region: unknown
    try {
      region = JSON.parse(data.other)
    } catch {
      region = null
    }
    if (!isJsonObjectValue(region)) {
      return err('other', '部署地区必须是 JSON 对象，例如 {"default":"us-central1"}')
    }
    if (!('default' in region)) return err('other', '部署地区必须包含 default 字段')
  }
  if (data.type === 57) {
    if (data.multi_key_mode !== 'single') return err('multi_key_mode', 'Codex 渠道不支持批量或多 key 创建')
    if (data.key.trim() && !isCodexCredential(data.key)) {
      return err('key', 'Codex 凭证必须是包含 access_token 和 account_id 的 JSON 对象')
    }
  }
  if (data.type === 41 && data.vertex_key_type === 'json' && data.key.trim() && !isVertexJsonKey(data.key)) {
    return err('key', 'Vertex AI service account key 必须是合法 JSON')
  }
  if (data.type === 41 && data.vertex_key_type === 'api_key' && data.multi_key_mode !== 'single') {
    return err('multi_key_mode', 'Vertex AI API Key 模式不支持批量或多 key 创建')
  }
  if (data.type === 41 && data.vertex_key_type === 'json' && data.multi_key_mode !== 'single' && data.key.trim()) {
    // 批量/多 key 必须是 JSON 数组
    try {
      const parsed = JSON.parse(data.key)
      if (!Array.isArray(parsed)) {
        return err('key', '批量或多 key 模式下 Vertex AI 必须是标准 JSON 数组，例如 [{...},{...}]')
      }
    } catch {
      return err('key', '批量或多 key 模式下 Vertex AI 必须是标准 JSON 数组，例如 [{...},{...}]')
    }
  }
  return null
}

// ============================================================================
// 提交 payload（对齐 transformFormDataToCreatePayload / transformFormDataToUpdatePayload）
// ============================================================================

export function transformFormDataToCreatePayload(formData: ChannelFormValues) {
  const mode = formData.multi_key_mode || 'single'
  const channel: Record<string, unknown> = {
    name: formData.name.trim(),
    type: formData.type,
    base_url: normalizeBaseUrl(formData.base_url) || null,
    key: formData.key,
    openai_organization: formData.openai_organization || null,
    models: formData.models
      .split(',')
      .map((m) => m.trim())
      .filter(Boolean)
      .join(','),
    group: formData.group.join(','),
    model_mapping: formData.model_mapping || null,
    priority: formData.priority || null,
    weight: formData.weight || null,
    test_model: formData.test_model || null,
    auto_ban: formData.auto_ban ?? 1,
    status: formData.status,
    status_code_mapping: formData.status_code_mapping || null,
    tag: formData.tag || null,
    remark: formData.remark || '',
    setting: buildSettingJSON(formData),
    param_override: formData.param_override || null,
    header_override: formData.header_override || null,
    settings: buildSettingsJSON(formData),
    other: formData.other || '',
  }
  Object.keys(channel).forEach((k) => {
    if (channel[k] === '') channel[k] = null
  })
  return {
    mode,
    multi_key_mode: mode === 'multi_to_single' ? formData.multi_key_type : undefined,
    batch_add_set_key_prefix_2_name: mode === 'batch' ? formData.batch_add_set_key_prefix_2_name : undefined,
    channel,
  }
}

export function transformFormDataToUpdatePayload(formData: ChannelFormValues) {
  const payload: Record<string, unknown> = {
    name: formData.name.trim(),
    type: formData.type,
    base_url: normalizeBaseUrl(formData.base_url) || '',
    openai_organization: formData.openai_organization || '',
    models: formData.models
      .split(',')
      .map((m) => m.trim())
      .filter(Boolean)
      .join(','),
    group: formData.group.join(','),
    model_mapping: formData.model_mapping || '',
    priority: formData.priority ?? 0,
    weight: formData.weight ?? 0,
    test_model: formData.test_model || '',
    auto_ban: formData.auto_ban ?? 1,
    status_code_mapping: formData.status_code_mapping || '',
    tag: formData.tag || '',
    remark: formData.remark || '',
    setting: buildSettingJSON(formData),
    param_override: formData.param_override || '',
    header_override: formData.header_override || '',
    settings: buildSettingsJSON(formData),
    other: formData.other || '',
  }
  if (formData.key && formData.key.trim()) {
    payload.key = formData.key
  }
  return payload
}

export const CHANNEL_FORM_DEFAULTS = CHANNEL_FORM_DEFAULT_VALUES
