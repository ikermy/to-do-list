import { createMutation, createQuery } from '@tanstack/svelte-query'
import { queryClient } from '../query-client'
import { pushToast } from '../toast.svelte'
import { api, ApiError, type Task } from './client'
import {
  connectNotifications,
  disconnectNotifications,
  fetchMe,
  logout as logoutRequest,
  type MeResponse,
} from './auth'

const TASKS_KEY = ['tasks', 'all'] as const

function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    return err.problem?.detail ?? err.problem?.title ?? err.message
  }
  if (err instanceof Error) {
    return err.message
  }
  return 'Не удалось выполнить запрос'
}

/** Loads all tasks; filtering happens client-side for instant UX. */
export function useTasksQuery(enabled: () => boolean = () => true) {
  return createQuery(
    () => ({
      queryKey: TASKS_KEY,
      queryFn: async (): Promise<Task[]> => {
        const { data, error, response } = await api.GET('/api/v1/tasks', {
          params: { query: { status: 'all' } },
        })
        if (error) throw new ApiError(response.status, error)
        return data ?? []
      },
      enabled: enabled(),
    }),
    () => queryClient,
  )
}

/** Current authentication state (Telegram login or guest mode). */
export function useMeQuery() {
  return createQuery(
    () => ({
      queryKey: ['me'],
      queryFn: fetchMe,
      staleTime: 0,
      // Always re-check when the user returns from Telegram (even right after
      // the initial load), so the connection banner updates without a reload.
      refetchOnWindowFocus: 'always',
    }),
    () => queryClient,
  )
}

/** Returns a deep link and opens Telegram to bind notifications. */
export function useConnectNotifications() {
  return createMutation(
    () => ({
      mutationFn: connectNotifications,
      onSuccess: (url) => {
        window.open(url, '_blank', 'noopener,noreferrer')
        pushToast('Откройте Telegram, нажмите «Start» и вернитесь сюда', 'success')
      },
      onError: (err) => pushToast(errorMessage(err)),
    }),
    () => queryClient,
  )
}

export function useDisconnectNotifications() {
  return createMutation(
    () => ({
      mutationFn: disconnectNotifications,
      onSuccess: () => {
        void queryClient.invalidateQueries({ queryKey: ['me'] })
      },
      onError: (err) => pushToast(errorMessage(err)),
    }),
    () => queryClient,
  )
}

export function useLogout() {
  return createMutation(
    () => ({
      mutationFn: logoutRequest,
      onSuccess: () => {
        const current = queryClient.getQueryData<MeResponse>(['me'])
        queryClient.setQueryData<MeResponse>(['me'], {
          authEnabled: current?.authEnabled ?? true,
          authenticated: false,
          telegramBotUsername: current?.telegramBotUsername,
        })
        queryClient.removeQueries({ queryKey: ['tasks'] })
      },
      onError: (err) => pushToast(errorMessage(err)),
    }),
    () => queryClient,
  )
}

export interface CreateTaskVariables {
  title: string
  dueAt?: string
  notifyTelegram: boolean
}

export function useCreateTask() {
  return createMutation(
    () => ({
      mutationFn: async (input: CreateTaskVariables): Promise<Task> => {
        const { data, error, response } = await api.POST('/api/v1/tasks', {
          body: {
            title: input.title,
            dueAt: input.dueAt,
            notifyTelegram: input.notifyTelegram,
          },
        })
        if (error) throw new ApiError(response.status, error)
        return data as Task
      },
      onSuccess: () => {
        void queryClient.invalidateQueries({ queryKey: ['tasks'] })
      },
      onError: (err) => pushToast(errorMessage(err)),
    }),
    () => queryClient,
  )
}

export interface ToggleVariables {
  id: string
  done: boolean
  version: number
}

export function useToggleTask() {
  return createMutation(
    () => ({
      mutationFn: async (vars: ToggleVariables): Promise<Task> => {
        const { data, error, response } = await api.PATCH('/api/v1/tasks/{id}', {
          params: { path: { id: vars.id } },
          body: { done: vars.done, version: vars.version },
        })
        if (error) throw new ApiError(response.status, error)
        return data as Task
      },
      onMutate: async (vars) => {
        await queryClient.cancelQueries({ queryKey: TASKS_KEY })
        const previous = queryClient.getQueryData<Task[]>(TASKS_KEY)
        queryClient.setQueryData<Task[]>(TASKS_KEY, (old) =>
          old?.map((task) => (task.id === vars.id ? { ...task, done: vars.done } : task)) ?? [],
        )
        return { previous }
      },
      onError: (err, _vars, context) => {
        if (context?.previous) {
          queryClient.setQueryData(TASKS_KEY, context.previous)
        }
        pushToast(errorMessage(err))
      },
      onSuccess: (updated) => {
        queryClient.setQueryData<Task[]>(TASKS_KEY, (old) =>
          old?.map((task) => (task.id === updated.id ? updated : task)) ?? [],
        )
      },
      onSettled: () => {
        void queryClient.invalidateQueries({ queryKey: ['tasks'] })
      },
    }),
    () => queryClient,
  )
}

export interface UpdateTaskScheduleVariables {
  id: string
  dueAt: string | null
  notifyTelegram: boolean
  version: number
}

/** Updates a task deadline and its Telegram reminder flag. */
export function useUpdateTaskSchedule() {
  return createMutation(
    () => ({
      mutationFn: async (vars: UpdateTaskScheduleVariables): Promise<Task> => {
        const { data, error, response } = await api.PATCH('/api/v1/tasks/{id}/schedule', {
          params: { path: { id: vars.id } },
          body: {
            dueAt: vars.dueAt,
            notifyTelegram: vars.notifyTelegram,
            version: vars.version,
          },
        })
        if (error) throw new ApiError(response.status, error)
        return data as Task
      },
      onMutate: async (vars) => {
        await queryClient.cancelQueries({ queryKey: TASKS_KEY })
        const previous = queryClient.getQueryData<Task[]>(TASKS_KEY)
        queryClient.setQueryData<Task[]>(TASKS_KEY, (old) =>
          old?.map((task) =>
            task.id === vars.id
              ? { ...task, dueAt: vars.dueAt, notifyTelegram: vars.notifyTelegram }
              : task,
          ) ?? [],
        )
        return { previous }
      },
      onError: (err, _vars, context) => {
        if (context?.previous) {
          queryClient.setQueryData(TASKS_KEY, context.previous)
        }
        pushToast(errorMessage(err))
      },
      onSuccess: (updated) => {
        queryClient.setQueryData<Task[]>(TASKS_KEY, (old) =>
          old?.map((task) => (task.id === updated.id ? updated : task)) ?? [],
        )
      },
      onSettled: () => {
        void queryClient.invalidateQueries({ queryKey: ['tasks'] })
      },
    }),
    () => queryClient,
  )
}

export interface DeleteVariables {
  id: string
}

export function useDeleteTask() {
  return createMutation(
    () => ({
      mutationFn: async (vars: DeleteVariables): Promise<void> => {
        const { error, response } = await api.DELETE('/api/v1/tasks/{id}', {
          params: { path: { id: vars.id } },
        })
        if (error) throw new ApiError(response.status, error)
      },
      onMutate: async (vars) => {
        await queryClient.cancelQueries({ queryKey: TASKS_KEY })
        const previous = queryClient.getQueryData<Task[]>(TASKS_KEY)
        queryClient.setQueryData<Task[]>(TASKS_KEY, (old) =>
          old?.filter((task) => task.id !== vars.id) ?? [],
        )
        return { previous }
      },
      onError: (err, _vars, context) => {
        if (context?.previous) {
          queryClient.setQueryData(TASKS_KEY, context.previous)
        }
        pushToast(errorMessage(err))
      },
      onSettled: () => {
        void queryClient.invalidateQueries({ queryKey: ['tasks'] })
      },
    }),
    () => queryClient,
  )
}
