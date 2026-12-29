/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { ModelSquareModel, ModelSquareVendor } from '../types'

export const MOCK_VENDORS: ModelSquareVendor[] = [
  { id: 'google', name: 'Google', icon: 'Google', count: 38 },
  { id: 'anthropic', name: 'Anthropic', icon: 'Anthropic', count: 23 },
  { id: 'openai', name: 'OpenAI', icon: 'OpenAI', count: 65 },
  { id: 'deepseek', name: 'DeepSeek', icon: 'DeepSeek', count: 12 },
  { id: 'qwen', name: 'Qwen', icon: 'Qwen', count: 13 },
  { id: 'wan', name: 'Wan', icon: 'Wan', count: 10 },
  { id: 'doubao', name: 'Doubao', icon: 'Doubao', count: 16 },
  { id: 'alibaba', name: 'Alibaba', icon: 'Alibaba', count: 22 },
  { id: 'bytedance', name: 'ByteDance', icon: 'ByteDance', count: 11 },
  { id: 'elevenlabs', name: 'ElevenLabs', icon: 'ElevenLabs', count: 4 },
  { id: 'flux', name: 'Flux', icon: 'Flux', count: 7 },
  { id: 'kling', name: 'Kling', icon: 'Kling', count: 5 },
  { id: 'meta', name: 'Meta', icon: 'Meta', count: 7 },
  { id: 'mimo', name: 'MiMo', icon: 'XiaomiMiMo', count: 1 },
  { id: 'midjourney', name: 'Midjourney', icon: 'Midjourney', count: 7 },
  { id: 'minimax', name: 'MiniMax', icon: 'Minimax', count: 11 },
  { id: 'moonshot', name: 'Moonshot', icon: 'Moonshot', count: 3 },
  { id: 'sandai', name: 'Sand.ai', icon: 'SandAI', count: 1 },
  { id: 'sora', name: 'Sora', icon: 'Sora', count: 2 },
  { id: 'typesafe', name: 'TypeSafe', icon: 'Typesafe', count: 2 },
  { id: 'vidu', name: 'Vidu', icon: 'Vidu', count: 2 },
  { id: 'zhipu', name: 'Zhipu', icon: 'Zhipu', count: 6 },
  { id: 'hunyuan', name: 'hunyuan', icon: 'Hunyuan', count: 4 },
  { id: 'xai', name: 'xAI', icon: 'XAI', count: 8 },
  { id: 'kuaishou', name: '快手', icon: 'Kling', count: 1 },
  { id: 'unknown', name: '未知供应商', icon: '', count: 1 },
]

export const MOCK_TAGS = [
  { id: 'all', label: 'All', count: 266 },
  { id: 'low-discount', label: 'Low discount', count: 30 },
  { id: 'free', label: 'Free', count: 1 },
]

const GPT_63_ASTRA_DETAIL = {
  longDescription:
    'GPT-6.3 Astra 是 OpenAI 推出的旗舰级多模态推理模型，支持文本、图像及音频输入，原生输出文本与代码。该资源通过 Azure 提供。模型拥有 105 万 Token 的上下文窗口，重点提升了复杂编程、视觉设计、深度研究及长时间任务执行能力，能够在执行过程中检查结果、修正错误并尝试不同的解决方案。',
  endpoints: [{ provider: 'openai', path: '/v1/chat/completions', method: 'POST' }],
  stableOrder: ['openai-of分组', 'openai-vip分组'],
  priceOrder: ['openai-vip分组', 'openai-of分组'],
  pricing: [
    {
      groupName: 'default分组',
      note: '暂无客户使用',
      billingMode: 'pay-as-you-go' as const,
      input: '$75.00',
      output: '$600.00',
    },
    {
      groupName: 'openai-of分组',
      note: '暂无客户使用',
      discount: '7.5折',
      billingMode: 'pay-as-you-go' as const,
      input: '$56.25',
      output: '$450.00',
    },
    {
      groupName: 'openai-vip分组',
      note: '暂无客户使用',
      discount: '4.2折',
      billingMode: 'pay-as-you-go' as const,
      input: '$31.50',
      output: '$252.00',
    },
  ],
}

export const MOCK_MODELS: ModelSquareModel[] = [
  {
    id: 'gpt-6.3-astra-featured',
    name: 'gpt-6.3-astra',
    vendorId: 'openai',
    capability: 'text',
    description:
      'GPT-6.3 Astra 是 OpenAI 推出的旗舰级多模态推理模型，支持文本、图像及音频输入，原生输出文本与代码。',
    tags: [],
    billingMode: 'tiered',
    officialPrice: {},
    featured: {
      highlights: ['持续推理', '原生音频理解', '视频细节复核'],
      inputPrice: '$1.20',
      outputPrice: '$6.00',
      successRate: '—',
    },
    detail: GPT_63_ASTRA_DETAIL,
  },
  {
    id: 'claude-fable-5-2-featured',
    name: 'claude-fable-5-2',
    vendorId: 'anthropic',
    capability: 'text',
    description:
      '文本与图像输入的多模态推理模型，由 Anthropic 推出，专为高难度技术任务、复杂推理和长程智能体工作流设计。',
    tags: [],
    billingMode: 'tiered',
    officialPrice: {},
    featured: {
      highlights: ['高级逻辑推理', '长期记忆体执行', '复杂代码分析与生成'],
      inputPrice: '$4.40',
      outputPrice: '$22.00',
      successRate: '—',
    },
  },
  {
    id: 'gemini-4-neon-featured',
    name: 'gemini-4-neon',
    vendorId: 'google',
    capability: 'text',
    description:
      '高性能推理与智能体模型，由 Google DeepMind 推出，基于 Gemini 4 Carbon 适配优化，专为复杂编程、深度分析及企业级工作流设计。',
    tags: [],
    billingMode: 'pay-as-you-go',
    officialPrice: {},
    featured: {
      highlights: ['深度推理', '智能体执行', '代码工程'],
      inputPrice: '$1.2',
      outputPrice: '$6',
      successRate: '—',
    },
  },
  {
    id: 'gpt-6.2-astra',
    name: 'gpt-6.2-astra',
    vendorId: 'openai',
    capability: 'text',
    description:
      '文本与图像输入的旗舰级推理模型，由 OpenAI 推出，定位于复杂专业工作、深度科研与软件工程。',
    tags: [],
    billingMode: 'tiered',
    discount: '最低4.2折',
    officialPrice: { input: '$8.00/M', output: '$40.00/M' },
    detail: GPT_63_ASTRA_DETAIL,
  },
  {
    id: 'claude-opus-5-5',
    name: 'claude-opus-5-5',
    vendorId: 'anthropic',
    capability: 'text',
    description: '文本与图像输入、文本输出的推理模型，主打长程智能体与复杂推理任务。',
    tags: [],
    billingMode: 'tiered',
    discount: '最低5.5折',
    officialPrice: { input: '$8.00/M', output: '$40.00/M' },
  },
  {
    id: 'gemini-helium',
    name: 'gemini-helium',
    vendorId: 'google',
    capability: 'text',
    description: 'Gemini Helium 是 Google DeepMind 基于 Gemini 架构推出的高性能多模态模型。',
    tags: [],
    billingMode: 'pay-as-you-go',
    discount: '最低4.0折',
    officialPrice: { input: '$3/M', output: '$15/M' },
  },
  {
    id: 'gemini-4-hydrogen',
    name: 'gemini-4-hydrogen',
    vendorId: 'google',
    capability: 'text',
    description:
      '文本、图像、音频与视频输入的多模态推理模型，面向复杂编程与深度分析。',
    tags: [],
    billingMode: 'pay-as-you-go',
    officialPrice: { input: '$2.50/M', output: '$12/M' },
  },
  {
    id: 'grok-4.7',
    name: 'grok-4.7',
    vendorId: 'xai',
    capability: 'text',
    description: '文本与图像输入的推理模型，xAI 面向编程、智能体与企业级工作流设计。',
    tags: [],
    billingMode: 'tiered',
    discount: '最低4.5折',
    officialPrice: { input: '$2.00/M', output: '$10.00/M' },
  },
  {
    id: 'deepseek-v4.1-flash-1214',
    name: 'deepseek-v4.1-flash-1214',
    vendorId: 'deepseek',
    capability: 'text',
    description: 'DeepSeek-V4.1-Flash-1214 是深度求索推出的高性价比推理模型。',
    tags: [],
    billingMode: 'pay-as-you-go',
    discount: '最低5.0折',
    officialPrice: { input: '$0.28/M', output: '$1.12/M' },
  },
  {
    id: 'gpt-image-2.6-sunburst',
    name: 'gpt-image-2.6-sunburst',
    vendorId: 'openai',
    capability: 'image',
    description: '文本与图像输入的专业图像生成及编辑模型，由 OpenAI 推出。',
    tags: [],
    billingMode: 'per-call',
    officialPrice: { perCall: '$0.2' },
  },
  {
    id: 'gemini-3-pro-image',
    name: 'gemini-3-pro-image',
    vendorId: 'google',
    capability: 'image',
    description: 'gemini-3-pro-image（内部代号 Nano Banana 3），面向高精度图像生成与编辑。',
    tags: [],
    billingMode: 'per-call',
    officialPrice: { perCall: '$0.14' },
  },
  {
    id: 'gemini-nano-banana-3',
    name: 'gemini-nano-banana-3',
    vendorId: 'google',
    capability: 'image',
    description: 'Gemini Nano Banana 3 是 Google 的多模态图像生成与编辑模型。',
    tags: [],
    billingMode: 'per-call',
    discount: '最低3.5折',
    officialPrice: { perCall: '$0.10' },
  },
  {
    id: 'flux-3-image',
    name: 'flux-3-image',
    vendorId: 'flux',
    capability: 'image',
    description: '文本与图像输入图像生成模型，Black Forest Labs 出品。',
    tags: [],
    billingMode: 'per-call',
    officialPrice: { perCall: '$0.05' },
  },
  {
    id: 'ByteDance-Seedream-5.0-pro',
    name: 'ByteDance-Seedream-5.0-pro',
    vendorId: 'bytedance',
    capability: 'image',
    description: 'ByteDance-Seedream-5.0-pro 是字节跳动 Seedream 系列图像生成模型。',
    tags: [],
    billingMode: 'per-call',
    discount: '最低4.0折',
    officialPrice: { perCall: '$0.03' },
  },
  {
    id: 'wan2.7-image-pro',
    name: 'wan2.7-image-pro',
    vendorId: 'wan',
    capability: 'image',
    description: 'wan2.7-image-pro 是阿里巴巴通义万相推出的图像生成模型。',
    tags: [],
    billingMode: 'per-call',
    officialPrice: { perCall: '$0.04' },
  },
  {
    id: 'gpt-6.3-astra-az',
    name: 'gpt-6.3-astra-az',
    vendorId: 'openai',
    capability: 'text',
    description:
      'GPT-6.3 Astra 是 OpenAI 推出的旗舰级多模态推理模型，支持文本、图像及音频输入，原生输出文本与代码。该资源通过 Azure 提供，...',
    tags: [],
    billingMode: 'pay-as-you-go',
    discount: '4.2折',
    officialPrice: { input: '$75/M', output: '$600/M' },
    detail: GPT_63_ASTRA_DETAIL,
  },
  {
    id: 'gpt-6.3-astra-all',
    name: 'gpt-6.3-astra',
    vendorId: 'openai',
    capability: 'text',
    description:
      'OpenAI 最新旗舰推理模型（2026-12-11 发布），面向复杂编程、视觉设计与深度研究。能遵循项目约定、自检结果，检查失败时会换...',
    tags: ['Hot'],
    billingMode: 'tiered',
    discount: '最低1.5折',
    officialPrice: { input: '$8.00/M', output: '$40.00/M' },
  },
  {
    id: 'gpt-6.1-terra-az',
    name: 'gpt-6.1-terra-az',
    vendorId: 'openai',
    capability: 'text',
    description:
      '文本与图像输入的多模态推理模型，由 OpenAI 推出，该资源渠道为 azure，定位于高效率视觉推理、精准电脑操作与专业办公自动化。',
    tags: [],
    billingMode: 'tiered',
    discount: '最低4.2折',
    officialPrice: { input: '$1.00/M', output: '$5.00/M' },
  },
  {
    id: 'gpt-6.1-terra',
    name: 'gpt-6.1-terra',
    vendorId: 'openai',
    capability: 'text',
    description:
      '文本与图像输入的多模态推理模型，由 OpenAI 推出，定位于高效率视觉推理、精准电脑操作与专业办公自动化。支持 1,050,000 Token...',
    tags: [],
    billingMode: 'tiered',
    discount: '最低1.5折',
    officialPrice: { input: '$1.00/M', output: '$5.00/M' },
  },
]
