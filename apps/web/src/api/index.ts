import { httpApi, type Api } from './client'
import { mockApi } from './mock'

export const MOCK = import.meta.env.VITE_MOCK === '1'
export const api: Api = MOCK ? mockApi : httpApi
export { AI_CAP_TITLE, aiCapOf, ApiError } from './client'
export type { Api } from './client'
