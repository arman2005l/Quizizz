<script>
  import Skeleton from './lib/ui/Skeleton.svelte';
  import EmptyState from './lib/ui/EmptyState.svelte';
  import {onMount} from 'svelte';
  import {api,errorCode} from './api.js';
  import {language,messages,formatDate,formatNumber} from './preferences.js';
  import ErrorMessage from './ErrorMessage.svelte';
  import StudentAuthForm from './StudentAuthForm.svelte';
  import ResultReview from './ResultReview.svelte';
  let copy = $derived(messages[$language]);
  let account = $state(false);
  let busy = $state(true);
  let error = $state('');
  /** @type {import('./api.js').SavedResult[]} */
  let results = $state([]);
  /** @type {import('./api.js').SavedResult | undefined} */
  let selected = $state();
  /** @param {() => Promise<void>} work */
  async function run(work) {
    busy = true; error = '';
    try {await work();} catch (failure) {error=errorCode(failure);}
    finally {busy=false;}
  }
  async function refresh() {
    account = (await api('/student/owner')).kind === 'student';
    if(account) results = await api('/student/results');
  }
  onMount(() => {void run(refresh);});
  /** @param {string} path */
  async function remove(path) {
    if(!confirm(path === '/student/account' ? copy.confirmDeleteStudentAccount : copy.confirmDeleteResult))return;
    await run(async () => {await api(path,'DELETE');selected=undefined;await refresh();});
  }
</script>
<section class="panel student-account">
  <h1>{account ? copy.myResults : copy.studentAccount}</h1>
  <ErrorMessage code={error}/>
  {#if busy}<Skeleton label={copy.waiting}/>{/if}
  {#if account}
    <div class="row">
      <button disabled={busy} onclick={() => run(async () => {await api('/student/auth/logout','POST');selected=undefined;results=[];await refresh();})}>{copy.logout}</button>
      <button disabled={busy} onclick={() => remove('/student/account')}>{copy.deleteStudentAccount}</button>
    </div>
    {#if selected}
      <button onclick={() => selected=undefined}>{copy.back}</button>
      <h2 dir="auto">{selected.quiz_title}</h2>
      <p>{formatDate(selected.exam_date,$language)} · {selected.exam_title}</p>
      <ResultReview result={selected}/>
      <button disabled={busy} onclick={() => selected && remove('/student/results/'+selected.id)}>{copy.deleteResult}</button>
    {:else if results.length}
      <ul class="tile-list">
        {#each results as result (result.id)}
          <li>
            <strong dir="auto">{result.quiz_title}</strong>
            <p>{formatDate(result.exam_date,$language)} · {formatNumber(result.score,$language)} / {formatNumber(result.max_score,$language)} · {formatNumber(Math.round(result.percent),$language)}%</p>
            <div class="row">
              <button disabled={busy} onclick={() => run(async () => {selected=await api('/student/results/'+result.id);})}>{copy.viewResult}</button>
              <button disabled={busy} onclick={() => remove('/student/results/'+result.id)}>{copy.deleteResult}</button>
            </div>
          </li>
        {/each}
      </ul>
    {:else if !busy}<EmptyState title={copy.noSavedResults}/>{/if}
  {:else if !busy}
    <StudentAuthForm onDone={() => {void run(refresh);}}/>
  {/if}
</section>
<style>.student-account{max-inline-size:42rem;margin-inline:auto}.student-account > .row{margin-block-end:var(--space-3)}</style>
