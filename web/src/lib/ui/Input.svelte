<script>
  /** @type {{label:string,children?:import('svelte').Snippet,value?:any}&import('svelte/elements').HTMLInputAttributes} */
  let {label,children,value=$bindable(),...rest}=$props();
</script>
<label class="ui-field">{label}<input {...rest} bind:value/></label>
