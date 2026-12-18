export * as System from '../../bindings/hantra/internal/app/system'
export * as Vault from '../../bindings/hantra/internal/app/vault'
export * as Servers from '../../bindings/hantra/internal/app/servers'
export * as Projects from '../../bindings/hantra/internal/app/projects'
export * as Deploys from '../../bindings/hantra/internal/app/deploys'
export type * from '../../bindings/hantra/internal/core/models'
export type { Server, Target, Run, Stage, GitCredential, RunFilter } from '../../bindings/hantra/internal/store/models'
export type { Status as VaultStatus } from '../../bindings/hantra/internal/vault/models'
export type { HostKeyInfo, Workload } from '../../bindings/hantra/internal/sshx/models'
export type { Status as DockerStatus, PullProgress } from '../../bindings/hantra/internal/dockerx/models'
export type { Result as DetectResult } from '../../bindings/hantra/internal/detect/models'

export interface AppError {
  code: string
  params: Record<string, string | undefined>
  detail: string
}

/** Normalise anything thrown by a bound call into {code, params, detail}. */
export function toAppError(e: unknown): AppError {
  const any = e as { cause?: unknown; message?: string; name?: string }
  const cause = any?.cause as { code?: string; params?: Record<string, string | undefined>; detail?: string } | undefined
  if (cause && typeof cause === 'object' && cause.code) {
    return { code: cause.code, params: cause.params ?? {}, detail: cause.detail ?? '' }
  }
  return { code: 'UNKNOWN', params: {}, detail: any?.message ?? String(e) }
}
