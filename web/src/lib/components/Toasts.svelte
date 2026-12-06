<script lang="ts">
  import { dismissToast, toasts } from '../toast.svelte'
</script>

<div class="pointer-events-none fixed inset-x-0 bottom-4 z-50 flex flex-col items-center gap-2 px-4">
  {#each toasts as toast (toast.id)}
    <div
      class="pointer-events-auto flex w-full max-w-sm items-start gap-3 rounded-xl border px-4 py-3 shadow-lg backdrop-blur {toast.kind ===
      'error'
        ? 'border-rose-200 bg-rose-50/95 text-rose-700 dark:border-rose-900 dark:bg-rose-950/90 dark:text-rose-200'
        : 'border-emerald-200 bg-emerald-50/95 text-emerald-700 dark:border-emerald-900 dark:bg-emerald-950/90 dark:text-emerald-200'}"
      role="status"
    >
      <p class="min-w-0 flex-1 text-sm">{toast.message}</p>
      <button
        type="button"
        class="shrink-0 rounded-md p-1 text-current opacity-60 transition hover:opacity-100 focus:outline-none focus:ring-2 focus:ring-current"
        aria-label="Закрыть уведомление"
        onclick={() => dismissToast(toast.id)}
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          class="h-4 w-4"
          aria-hidden="true"
        >
          <path d="M18 6L6 18M6 6l12 12" />
        </svg>
      </button>
    </div>
  {/each}
</div>
