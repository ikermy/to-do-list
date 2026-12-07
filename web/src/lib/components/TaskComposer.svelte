<script lang="ts">
  interface Props {
    onadd: (title: string, dueAt: string | undefined, notifyTelegram: boolean) => void
    disabled?: boolean
    notificationsAvailable?: boolean
  }

  let { onadd, disabled = false, notificationsAvailable = false }: Props = $props()
  let title = $state('')
  let dueAtLocal = $state('')
  let notifyTelegram = $state(true)

  function submit(event: SubmitEvent) {
    event.preventDefault()
    const value = title.trim()
    if (!value) return

    let dueAt: string | undefined
    if (dueAtLocal) {
      const parsed = new Date(dueAtLocal)
      if (!Number.isNaN(parsed.getTime())) {
        dueAt = parsed.toISOString()
      }
    }

    const notify = !!dueAt && notificationsAvailable && notifyTelegram
    onadd(value, dueAt, notify)
    title = ''
    dueAtLocal = ''
    notifyTelegram = true
  }
</script>

<form class="flex flex-col gap-2" onsubmit={submit}>
  <div class="flex flex-col gap-2 sm:flex-row sm:items-stretch">
    <input
      bind:value={title}
      type="text"
      maxlength={500}
      placeholder="Что нужно сделать?"
      aria-label="Новая задача"
      class="min-w-0 flex-1 rounded-xl border border-slate-200 bg-white/80 px-4 py-3 text-slate-900 shadow-sm outline-none transition placeholder:text-slate-400 focus:border-indigo-400 focus:ring-4 focus:ring-indigo-500/10 dark:border-slate-700 dark:bg-slate-900/70 dark:text-slate-100 dark:placeholder:text-slate-500"
      onkeydown={(event) => {
        if (event.key === 'Escape') {
          title = ''
          dueAtLocal = ''
        }
      }}
    />
    <div class="flex items-stretch gap-2">
      <input
        bind:value={dueAtLocal}
        type="datetime-local"
        aria-label="Срок выполнения (необязательно)"
        title="Срок выполнения (необязательно)"
        class="min-w-0 flex-1 rounded-xl border border-slate-200 bg-white/80 px-3 py-3 text-sm text-slate-700 shadow-sm outline-none transition focus:border-indigo-400 focus:ring-4 focus:ring-indigo-500/10 sm:w-44 sm:flex-none dark:border-slate-700 dark:bg-slate-900/70 dark:text-slate-200 [color-scheme:light] dark:[color-scheme:dark]"
      />
      <button
        type="submit"
        disabled={disabled || title.trim().length === 0}
        class="shrink-0 rounded-xl bg-indigo-600 px-5 py-3 font-medium text-white shadow-sm transition hover:bg-indigo-500 focus:outline-none focus:ring-4 focus:ring-indigo-500/30 disabled:cursor-not-allowed disabled:opacity-40"
      >
        Добавить
      </button>
    </div>
  </div>

  {#if notificationsAvailable}
    <label
      class="flex w-fit cursor-pointer select-none items-center gap-2 text-xs text-slate-500 transition {dueAtLocal
        ? ''
        : 'opacity-50'} dark:text-slate-400"
      title={dueAtLocal ? 'Отправить напоминание в Telegram' : 'Сначала укажите срок'}
    >
      <input
        type="checkbox"
        bind:checked={notifyTelegram}
        disabled={!dueAtLocal}
        class="peer sr-only"
      />
      <span
        class="relative h-5 w-9 shrink-0 rounded-full transition {notifyTelegram && dueAtLocal
          ? 'bg-indigo-600'
          : 'bg-slate-300 dark:bg-slate-700'} peer-focus-visible:ring-2 peer-focus-visible:ring-indigo-400"
      >
        <span
          class="absolute left-0.5 top-0.5 h-4 w-4 rounded-full bg-white shadow transition {notifyTelegram &&
          dueAtLocal
            ? 'translate-x-4'
            : 'translate-x-0'}"
        ></span>
      </span>
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        class="h-4 w-4"
        aria-hidden="true"
      >
        <path d="M22 2 11 13" />
        <path d="M22 2 15 22l-4-9-9-4 20-7Z" />
      </svg>
      <span>Уведомить в Telegram</span>
    </label>
  {/if}
</form>
