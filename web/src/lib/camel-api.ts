import { apiGo } from './api'
import { toCamel, toSnake } from './field-names'

type Answer = Promise<{ data: any }>

/** apiGo for pages that use camelCase: renames the fields on the way out and back. */
export const camelApi = {
  get: async (url: string): Answer => ({ data: toCamel((await apiGo.get(url)).data) }),
  post: async (url: string, body?: unknown): Answer => ({ data: toCamel((await apiGo.post(url, toSnake(body))).data) }),
  put: async (url: string, body?: unknown): Answer => ({ data: toCamel((await apiGo.put(url, toSnake(body))).data) }),
  delete: async (url: string): Answer => ({ data: toCamel((await apiGo.delete(url)).data) }),
}
