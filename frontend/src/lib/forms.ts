import type { AppError } from './api'
import type { Issue } from './validate'
import { tk } from './i18n.svelte'

/** The message for a validation error on one of the given fields, or ''. */
export function fieldError(err: AppError | null, ...fields: string[]): string {
  if (!err || err.code !== 'INVALID_INPUT') return ''
  const f = err.params.field ?? ''
  if (!fields.includes(f)) return ''
  const label = tk(`field.${f}`, {}, f)
  const msg = tk(`invalid.${err.params.reason ?? 'format'}`, { ...err.params, field: label })
  const hint = err.params.hint ? tk(`invalidHint.${err.params.hint}`, err.params, '') : ''
  return hint ? `${msg} ${hint}` : msg
}

/** True when the error belongs to a field shown in the form (so no card). */
export function onField(err: AppError | null, ...fields: string[]): boolean {
  return fieldError(err, ...fields) !== ''
}

/** The message for a client side check, or ''. */
export function issueMsg(field: string, issue: Issue): string {
  if (!issue) return ''
  const p = issue.params ?? {}
  const msg = tk(`invalid.${issue.reason}`, { ...p, field: tk(`field.${field}`, {}, field) })
  const hint = p.hint ? tk(`invalidHint.${p.hint}`, p, '') : ''
  return hint ? `${msg} ${hint}` : msg
}
