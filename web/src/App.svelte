<script lang="ts">
  import { onMount } from 'svelte'
  import type { Task } from './lib/api/client'
  import {
    useConnectNotifications,
    useCreateTask,
    useDeleteTask,
    useDisconnectNotifications,
    useLogout,
    useMeQuery,
    useTasksQuery,
    useToggleTask,
    useUpdateTaskSchedule,
  } from './lib/api/tasks.svelte'
  import FilterTabs from './lib/components/FilterTabs.svelte'
  import TaskComposer from './lib/components/TaskComposer.svelte'
  import TaskList from './lib/components/TaskList.svelte'
  import TelegramLogin from './lib/components/TelegramLogin.svelte'
  import ThemeToggle from './lib/components/ThemeToggle.svelte'
  import Toasts from './lib/components/Toasts.svelte'
  import { pushToast } from './lib/toast.svelte'
  import type { Counts, Filter } from './lib/types'

  const meQuery = useMeQuery()
  const me = $derived(meQuery.data)
  const authenticated = $derived(me?.authenticated === true)
  const requiresLogin = $derived(!!me && me.authEnabled && !me.authenticated)

  const tasksQuery = useTasksQuery(() => authenticated)
  const createTask = useCreateTask()
  const toggleTask = useToggleTask()
  const deleteTask = useDeleteTask()
  const logoutMutation = useLogout()
  const connectNotifications = useConnectNotifications()
  const disconnectNotifications = useDisconnectNotifications()
  const scheduleTask = useUpdateTaskSchedule()

  const notificationsAvailable = $derived(
    me?.authEnabled === true && me?.notificationsConnected === true,
  )

  let filter = $state<Filter>('all')
  let waitingForNotifications = $state(false)
  let waitingTimeout: ReturnType<typeof setTimeout> | undefined

  const allTasks = $derived(tasksQuery.data ?? [])

  const counts = $derived<Counts>({
    all: allTasks.length,
    active: allTasks.filter((task) => !task.done).length,
    done: allTasks.filter((task) => task.done).length,
  })

  const visibleTasks = $derived(
    filter === 'active'
      ? allTasks.filter((task) => !task.done)
      : filter === 'done'
        ? allTasks.filter((task) => task.done)
        : allTasks,
  )

  const busyIds = $derived.by(() => {
    const ids = new Set<string>()
    if (toggleTask.isPending && toggleTask.variables) {
      ids.add(toggleTask.variables.id)
    }
    if (deleteTask.isPending && deleteTask.variables) {
      ids.add(deleteTask.variables.id)
    }
    if (scheduleTask.isPending && scheduleTask.variables) {
      ids.add(scheduleTask.variables.id)
    }
    return ids
  })

  const authUrl = $derived(
    typeof window === 'undefined'
      ? '/api/v1/auth/telegram'
      : `${window.location.origin}/api/v1/auth/telegram`,
  )

  const displayName = $derived(
    me?.user?.firstName || me?.user?.username || 'Профиль',
  )

  onMount(() => {
    const url = new URL(window.location.href)
    if (url.searchParams.get('auth_error')) {
      pushToast('Не удалось войти через Telegram. Попробуйте ещё раз.')
      url.searchParams.delete('auth_error')
      window.history.replaceState({}, '', url.toString())
    }

    // Mobile browsers don't always fire `focus` when returning from the
    // Telegram app, so re-check auth state whenever the tab becomes visible.
    function handleVisibility() {
      if (document.visibilityState === 'visible') {
        void meQuery.refetch()
      }
    }
    document.addEventListener('visibilitychange', handleVisibility)
    return () => document.removeEventListener('visibilitychange', handleVisibility)
  })

  function startWaitingForNotifications() {
    waitingForNotifications = true
    clearTimeout(waitingTimeout)
    waitingTimeout = setTimeout(() => {
      waitingForNotifications = false
    }, 3 * 60_000)
  }

  // While the user confirms the bot in Telegram, poll /auth/me so the banner
  // flips to "connected" on its own, without a manual page reload.
  $effect(() => {
    if (!waitingForNotifications) {
      return
    }
    const id = setInterval(() => {
      void meQuery.refetch()
    }, 2500)
    return () => clearInterval(id)
  })

  $effect(() => {
    if (me?.notificationsConnected) {
      waitingForNotifications = false
      clearTimeout(waitingTimeout)
    }
  })

  function handleCreate(title: string, dueAt: string | undefined, notifyTelegram: boolean) {
    createTask.mutate({ title, dueAt, notifyTelegram })
  }

  function handleToggle(task: Task) {
    toggleTask.mutate({ id: task.id, done: !task.done, version: task.version })
  }

  function handleDelete(task: Task) {
    deleteTask.mutate({ id: task.id })
  }

  function handleUpdateSchedule(task: Task, dueAt: string | null, notifyTelegram: boolean) {
    scheduleTask.mutate({ id: task.id, dueAt, notifyTelegram, version: task.version })
  }
</script>

{#if meQuery.isPending}
  <main class="flex min-h-screen items-center justify-center px-4">
    <div
      class="h-9 w-9 animate-spin rounded-full border-2 border-indigo-500 border-t-transparent"
      aria-label="Загрузка"
    ></div>
  </main>
{:else if meQuery.isError}
  <main class="flex min-h-screen items-center justify-center px-4">
    <div
      class="relative flex max-w-sm flex-col items-center gap-3 rounded-2xl border border-rose-200 bg-rose-50/80 px-6 py-8 text-center dark:border-rose-900 dark:bg-rose-950/40"
    >
      <div class="absolute right-3 top-3">
        <ThemeToggle />
      </div>
      <p class="text-sm text-rose-700 dark:text-rose-200">
        Не удалось определить статус входа
      </p>
      <button
        type="button"
        class="rounded-lg bg-rose-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-rose-500"
        onclick={() => meQuery.refetch()}
      >
        Повторить
      </button>
    </div>
  </main>
{:else if requiresLogin}
  <main class="mx-auto flex min-h-screen w-full max-w-md flex-col items-center justify-center px-4 py-10">
    <div
      class="relative w-full rounded-2xl border border-slate-200/80 bg-white/80 p-8 text-center shadow-xl shadow-slate-200/40 backdrop-blur dark:border-slate-800 dark:bg-slate-900/70 dark:shadow-black/20"
    >
      <div class="absolute right-3 top-3">
        <ThemeToggle />
      </div>
      <h1 class="text-2xl font-bold tracking-tight text-slate-900 dark:text-white">
        Список задач
      </h1>
      <p class="mt-2 text-sm text-slate-500 dark:text-slate-400">
        Войдите через Telegram, чтобы продолжить
      </p>
      <div class="mt-6">
        <TelegramLogin botUsername={me?.telegramBotUsername ?? ''} {authUrl} />
      </div>
      <p class="mt-6 text-xs text-slate-400 dark:text-slate-500">
        Задачи привязаны к вашему Telegram-аккаунту
      </p>
    </div>
  </main>
{:else}
  <main class="mx-auto flex min-h-screen w-full max-w-2xl flex-col px-4 py-10 sm:py-16">
    <header class="mb-8">
      <div class="flex items-end justify-between gap-4">
        <div>
          <h1 class="text-3xl font-bold tracking-tight text-slate-900 dark:text-white">
            Список задач
          </h1>
          <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
            {counts.active}
            активных · {counts.done}
            выполнено
          </p>
        </div>
        <div class="flex items-center gap-2">
          <ThemeToggle />
          {#if me?.authEnabled && me.user}
            <span
              class="hidden max-w-[10rem] truncate text-sm font-medium text-slate-600 sm:inline dark:text-slate-300"
            >
              {displayName}
            </span>
            <button
              type="button"
              class="rounded-lg border border-slate-200 px-3 py-1.5 text-xs font-medium text-slate-600 transition hover:border-rose-300 hover:text-rose-600 disabled:opacity-50 dark:border-slate-700 dark:text-slate-300 dark:hover:border-rose-800 dark:hover:text-rose-300"
              disabled={logoutMutation.isPending}
              onclick={() => logoutMutation.mutate()}
            >
              Выйти
            </button>
          {:else}
            <span
              class="rounded-full bg-indigo-600/10 px-3 py-1 text-xs font-medium text-indigo-600 dark:bg-indigo-400/10 dark:text-indigo-300"
            >
              Go · Svelte 5
            </span>
          {/if}
        </div>
      </div>
    </header>

    {#if me?.authEnabled}
      <div
        class="mb-4 flex flex-col gap-2 rounded-xl border px-4 py-3 text-sm sm:flex-row sm:items-center sm:justify-between {me.notificationsConnected
          ? 'border-emerald-200 bg-emerald-50/70 text-emerald-700 dark:border-emerald-900 dark:bg-emerald-950/40 dark:text-emerald-200'
          : 'border-slate-200 bg-white/60 text-slate-600 dark:border-slate-800 dark:bg-slate-900/50 dark:text-slate-300'}"
      >
        {#if me.notificationsConnected}
          <span>🔔 Уведомления в Telegram включены</span>
          <button
            type="button"
            class="self-start rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium transition hover:opacity-80 disabled:opacity-50 dark:border-slate-600 sm:self-auto"
            disabled={disconnectNotifications.isPending}
            onclick={() => disconnectNotifications.mutate()}
          >
            Отключить
          </button>
        {:else}
          <span>
            {waitingForNotifications
              ? 'Ожидаем подтверждение в Telegram…'
              : 'Включите напоминания о задачах в Telegram'}
          </span>
          <button
            type="button"
            class="self-start rounded-lg bg-indigo-600 px-3 py-1.5 text-xs font-medium text-white transition hover:bg-indigo-500 disabled:opacity-50 sm:self-auto"
            disabled={connectNotifications.isPending}
            onclick={() =>
              connectNotifications.mutate(undefined, {
                onSuccess: startWaitingForNotifications,
              })}
          >
            {connectNotifications.isPending
              ? 'Открываем…'
              : waitingForNotifications
                ? 'Открыть Telegram ещё раз'
                : 'Подключить уведомления'}
          </button>
        {/if}
      </div>
    {/if}

    <section
      class="rounded-2xl border border-slate-200/80 bg-white/70 p-4 shadow-xl shadow-slate-200/40 backdrop-blur sm:p-6 dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-black/20"
    >
      <TaskComposer
        onadd={handleCreate}
        disabled={createTask.isPending}
        {notificationsAvailable}
      />

      <div class="mt-4">
        <FilterTabs value={filter} {counts} onchange={(next) => (filter = next)} />
      </div>

      <div class="mt-4">
        {#if tasksQuery.isError}
          <div
            class="flex flex-col items-center gap-3 rounded-xl border border-rose-200 bg-rose-50/70 px-6 py-8 text-center dark:border-rose-900 dark:bg-rose-950/40"
          >
            <p class="text-sm text-rose-700 dark:text-rose-200">
              Не удалось загрузить задачи
            </p>
            <button
              type="button"
              class="rounded-lg bg-rose-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-rose-500"
              onclick={() => tasksQuery.refetch()}
            >
              Повторить
            </button>
          </div>
        {:else}
          <TaskList
            tasks={visibleTasks}
            {busyIds}
            loading={tasksQuery.isPending}
            {notificationsAvailable}
            ontoggle={handleToggle}
            ondelete={handleDelete}
            onupdateschedule={handleUpdateSchedule}
          />
        {/if}
      </div>
    </section>

    <footer class="mt-6 text-center text-xs text-slate-400 dark:text-slate-600">
      Optimistic UI · TanStack Query · Clean Architecture
    </footer>
  </main>
{/if}

<Toasts />
