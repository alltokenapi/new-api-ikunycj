// Keep the displayed version coupled to the callable model ID.
export function getSeedanceVariant(modelName: string): string | undefined {
  if (
    modelName.startsWith('dreamina-seedance-') ||
    modelName.startsWith('seedance-1-0-pro-')
  ) {
    return 'BytePlus'
  }
  if (modelName.startsWith('doubao-seedance-')) return 'Volcengine'
  if (modelName.startsWith('byteplus/seedance-')) return 'BytePlus · Modelink'
  if (modelName.startsWith('bytedance/seedance-')) return 'Volcengine · Modelink'
}
