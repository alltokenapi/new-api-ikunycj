export function getSeedanceDisplayName(modelName: string): string | undefined {
  const match = /^(?:(?:dreamina|doubao)-)?seedance-(\d+)-(\d+)(?:-([a-z][a-z0-9]*(?:-[a-z][a-z0-9]*)*))?(?:-\d{6})?$/.exec(
    modelName
  )
  if (!match) return undefined

  const [, major, minor, version] = match
  const variant = version
    ?.split('-')
    .map((part) =>
      part === 'i2v' || part === 't2v'
        ? part.toUpperCase()
        : part.charAt(0).toUpperCase() + part.slice(1)
    )
    .join(' ')
  return variant ? `Seedance ${major}.${minor} ${variant}` : `Seedance ${major}.${minor}`
}
