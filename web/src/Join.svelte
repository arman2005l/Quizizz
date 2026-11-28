<script>
  import {onMount} from 'svelte';
  import {api, errorCode} from './api.js';
  import ErrorMessage from './ErrorMessage.svelte';
  import {language, messages} from './preferences.js';
  /** @type {{code: string}} */
  let {code} = $props();
  let copy = $derived(messages[$language]);
  let pending = $state(true);
  let error = $state('');
  /** @type {import('./api.js').ResolvedExam | undefined} */
  let exam = $state();
  async function check() {
    pending = true;
    error = '';
    try { exam = await api('/join/' + encodeURIComponent(code)); }
    catch (failure) { error = errorCode(failure); }
    finally { pending = false; }
  }
  onMount(() => { void check(); });
</script>

<section class="panel join">
  <h1>{copy.joinExam}</h1>
  <ErrorMessage code={error} />
  {#if pending}
    <p role="status">{copy.waiting}</p>
  {:else if !error && exam}
    {#if exam.exists}<h2 dir="auto">{exam.title}</h2>{/if}
    <p role="status" class:open={exam.joinable}>
      {exam.joinable ? copy.joinOpen : exam.exists ? copy.joinClosed : copy.joinMissing}
    </p>
    {#if exam.joinable}<p class="muted">{copy.joinStub}</p>{/if}
  {/if}
  <p><bdi dir="ltr">{code}</bdi></p>
  <button disabled={pending} onclick={check}>{copy.refresh}</button>
</section>

<style>
  .join { max-inline-size: 32rem; margin-inline: auto; }
  .open { color: var(--success); }
</style>
