<script>
  /** @type {{label:string,children?:import('svelte').Snippet,value?:any}&import('svelte/elements').HTMLSelectAttributes} */
  let {label,children,value=$bindable(),...rest}=$props();
</script>
<label class="ui-field">{label}<select {...rest} bind:value>{@render children?.()}</select></label>
