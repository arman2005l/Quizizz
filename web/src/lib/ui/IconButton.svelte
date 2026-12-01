<script>
  /** @type {{label:string,children?:import('svelte').Snippet,loading?:boolean}&import('svelte/elements').HTMLButtonAttributes} */
  let {label,children,loading=false,disabled=false,...rest}=$props();
</script>
<button type="button" {...rest} class={['ui-icon-button',rest.class]} aria-label={label} title={label} disabled={disabled||loading} aria-busy={loading}>{@render children?.()}</button>
