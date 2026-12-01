<script>
  /** @type {{title:string,children?:import('svelte').Snippet}} */
  let {title,children}=$props();
</script>
<div class="ui-empty"><svg width="64" height="64" viewBox="0 0 64 64" fill="none" aria-hidden="true"><rect x="10" y="12" width="44" height="40" rx="10" fill="var(--primary-soft)" stroke="currentColor" stroke-width="2"/><path d="M22 26h20M22 34h14" stroke="currentColor" stroke-width="3" stroke-linecap="round"/><circle cx="46" cy="46" r="9" fill="var(--success-soft)" stroke="var(--success)" stroke-width="2"/></svg><strong>{title}</strong>{@render children?.()}</div>
