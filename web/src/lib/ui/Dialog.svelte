<script>
  /** @type {{label:string,open?:boolean,children?:import('svelte').Snippet}} */
  let {label,open=$bindable(false),children}=$props();
  /** @type {HTMLDialogElement} */
  let dialog;
  $effect(()=>{if(open&&!dialog.open)dialog.showModal();else if(!open&&dialog.open)dialog.close();});
</script>
<dialog bind:this={dialog} aria-label={label} class="ui-dialog" onclose={()=>open=false}>{@render children?.()}</dialog>
