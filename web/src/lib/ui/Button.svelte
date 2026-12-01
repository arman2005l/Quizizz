<script>
  /** @type {{children?:import('svelte').Snippet,variant?:string,loading?:boolean,disabled?:boolean}&import('svelte/elements').HTMLButtonAttributes} */
  let {children,variant='secondary',loading=false,disabled=false,...rest}=$props();
</script>
<button type="button" {...rest} class={[variant==='primary'?'primary':'',rest.class]} disabled={disabled||loading} aria-busy={loading}>{@render children?.()}</button>
