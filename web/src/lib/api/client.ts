import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

export type Task = components['schemas']['Task']
export type Problem = components['schemas']['Problem']
export type TaskStatusFilter = components['schemas']['TaskStatusFilter']

export const api = createClient<paths>({ baseUrl: '' })

/**
 * ApiError wraps a failed request together with the RFC 7807 problem detail,
 * so the UI can surface meaningful, localized messages.
 */
export class ApiError extends Error {
  readonly status: number
  readonly problem?: Problem

  constructor(status: number, problem?: Problem) {
    super(problem?.detail ?? problem?.title ?? `Request failed with status ${status}`)
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
  }
}
