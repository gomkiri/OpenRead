import { fetchAPI } from '../api/client'

export async function localImage(path: string, signal: AbortSignal): Promise<string> {
  const source = new URL(path, location.origin)
  if (!/^\/api\/books\/\d+\/(?:cover|chapters\/\d+\/image)$/.test(source.pathname)) {
    throw new Error('Invalid book image')
  }
  const response = await fetchAPI(source.href, { signal })
  if (!response.ok) throw new Error('Image could not load')
  return URL.createObjectURL(await response.blob())
}
