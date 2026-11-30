<script>
  import {onMount} from 'svelte';
  import {api,errorCode} from './api.js';
  import {language,messages} from './preferences.js';
  import ErrorMessage from './ErrorMessage.svelte';
  import StudentAuthForm from './StudentAuthForm.svelte';
  /** @type {{code: string, expanded?: boolean}} */
  let {code,expanded=false} = $props();
  let copy = $derived(messages[$language]);
  let open = $state(false);
  $effect(() => {if(expanded) open = true;});
  let account = $state(false);
  let saved = $state(false);
  let busy = $state(false);
  let error = $state('');
  onMount(async () => {try {account = (await api('/student/owner')).kind === 'student';} catch (failure) {error=errorCode(failure);}});
  async function link() {
    busy = true; error = '';
    try {await api('/exams/'+encodeURIComponent(code)+'/link','POST');saved=true;}
    catch (failure) {error=errorCode(failure);}
    finally {busy=false;}
  }
</script>
<aside class="notice">
  {#if saved}
    <p role="status">{copy.resultLinked}</p>
    <a href="/student">{copy.myResults}</a>
  {:else}
    <p>{copy.saveResultPrompt}</p>
    <ErrorMessage code={error}/>
    {#if account}
      <button disabled={busy} onclick={link}>{copy.saveResult}</button>
    {:else if open}
      <StudentAuthForm {code} initial="register" onDone={() => {saved=true;account=true;}}/>
    {:else}
      <button onclick={() => open=true}>{copy.saveResult}</button>
    {/if}
  {/if}
</aside>
<style>.notice{margin-block-start:var(--space-3);border:1px solid var(--border)}.notice p{margin-block-start:0}</style>
