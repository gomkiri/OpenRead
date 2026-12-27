export const isAndroid = import.meta.env.MODE === 'android'

declare global {
  interface Window {
    __openReadApiToken?: string
    __openReadBack?: () => boolean
  }
}
