<script lang="ts">
  import { onMount } from 'svelte'

  const STORAGE_KEY = 'theme'

  let dark = $state(
    typeof document !== 'undefined' && document.documentElement.classList.contains('dark'),
  )

  function apply(value: boolean) {
    dark = value
    document.documentElement.classList.toggle('dark', value)
  }

  function toggle() {
    const next = !dark
    apply(next)
    try {
      localStorage.setItem(STORAGE_KEY, next ? 'dark' : 'light')
    } catch {
      // Ignore storage errors (private mode); the choice lasts for this session.
    }
  }

  onMount(() => {
    dark = document.documentElement.classList.contains('dark')

    // While the user has not chosen a theme manually, follow the OS setting.
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    function onChange(event: MediaQueryListEvent) {
      try {
        if (localStorage.getItem(STORAGE_KEY)) return
      } catch {
        return
      }
      apply(event.matches)
    }
    media.addEventListener('change', onChange)
    return () => media.removeEventListener('change', onChange)
  })
</script>

<button
  type="button"
  class="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-slate-200 text-slate-500 transition hover:border-indigo-300 hover:text-indigo-600 focus:outline-none focus:ring-2 focus:ring-indigo-400 dark:border-slate-700 dark:text-slate-300 dark:hover:border-indigo-700 dark:hover:text-indigo-300"
  aria-label={dark ? 'Включить светлую тему' : 'Включить тёмную тему'}
  title={dark ? 'Светлая тема' : 'Тёмная тема'}
  onclick={toggle}
>
  {#if dark}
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
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
    </svg>
  {:else}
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
      <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
    </svg>
  {/if}
</button>
