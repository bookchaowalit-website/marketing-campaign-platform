// The Go API writes field names in snake_case; the affiliate and integration pages use camelCase.

type Rename = (key: string) => string

function rename(value: unknown, change: Rename): unknown {
  if (Array.isArray(value)) return value.map((item) => rename(item, change))
  if (value === null || typeof value !== 'object') return value
  return Object.fromEntries(Object.entries(value).map(([key, item]) => [change(key), rename(item, change)]))
}

export const toCamel = (value: unknown) => rename(value, (key) => key.replace(/_([a-z0-9])/g, (_, c: string) => c.toUpperCase()))
export const toSnake = (value: unknown) => rename(value, (key) => key.replace(/[A-Z]/g, (c) => `_${c.toLowerCase()}`))
