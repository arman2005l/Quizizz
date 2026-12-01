<script>
  import Skeleton from './lib/ui/Skeleton.svelte';
  import EmptyState from './lib/ui/EmptyState.svelte';
  import {onMount} from 'svelte';
  import {api, errorCode} from './api.js';
  import ErrorMessage from './ErrorMessage.svelte';
  import {language, messages, formatDate, formatNumber} from './preferences.js';
  import Badge from './lib/ui/Badge.svelte';

  /** @type {{account: boolean}} */
  let {account} = $props();
  let copy = $derived(messages[$language]);
  /** @type {import('./api.js').Quiz[]} */
  let quizzes = $state([]);
  let pending = $state(true);
  let loaded = $state(false);
  let error = $state('');
  let title = $state('');
  /** @type {import('./api.js').Class[]} */
  let classes = $state([]);
  let filter = $state('all');
  let className = $state('');
  let description = $state('');
  let mode = $state('');
  let selectedID = $state(0);
  let drawer=$state(false);
  /** @type {Record<number,import('./api.js').Exam|undefined>} */
  let latest=$state({});
  /** @type {HTMLDialogElement} */
  let dialog;

  onMount(() => { void run(async () => {
    await refresh();
    loaded = true;
  }); });

  async function refresh() {
    if (account) classes = await api('/classes');
    await loadQuizzes();
  }
  async function loadQuizzes() {
    quizzes = await api('/quizzes' + (account ? '?class=' + filter : ''));
    const histories=await Promise.allSettled(quizzes.map(async quiz=>[quiz.id,(await api('/quizzes/'+quiz.id+'/exams'))[0]]));
    latest=Object.fromEntries(histories.filter(item=>item.status==='fulfilled').map(item=>item.value));
  }
  /** @param {number} id @param {boolean} start */
  function quickAction(id,start){
    void run(async()=>{const row=await api('/quizzes/'+id+(start?'/start-exam':'/duplicate'),'POST');location.assign(start?'/quizzes/'+id+'/exams/'+row.id:'/quizzes/'+row.id)});
  }
  /** @param {string} action @param {import('./api.js').Class} [item] */
  function openDialog(action, item) {
    mode = action;
    className = item?.name ?? '';
    description = item?.description ?? '';
    selectedID = item?.id ?? 0;
    dialog.showModal();
  }
  /** @param {SubmitEvent} event */
  function saveClass(event) {
    event.preventDefault();
    void run(async () => {
      if (mode === 'create') await api('/classes','POST',{name: className, description});
      else if (mode === 'rename') await api('/classes/' + selectedID,'PUT',{name: className});
      else {
        await api('/classes/' + selectedID + '?confirm=true','DELETE');
        if (filter === String(selectedID)) filter = 'all';
      }
      dialog.close();
      await refresh();
    });
  }
  /** @param {() => Promise<void>} work */
  async function run(work) {
    error = '';
    pending = true;
    try { await work(); }
    catch (failure) { error = errorCode(failure); }
    finally { pending = false; }
  }

  /** @param {SubmitEvent} event */
  function create(event) {
    event.preventDefault();
    void run(async () => {
      const quiz = await api('/quizzes', 'POST', {title});
      if (account && !['all','unassigned'].includes(filter)) await api('/quizzes/' + quiz.id + '/class','PUT',{class_id: Number(filter)});
      location.assign('/quizzes/' + quiz.id);
    });
  }
</script>

<div class="dashboard" class:with-classes={account}>
{#if account}
  <aside class="panel class-sidebar" class:expanded={drawer}>
    <button class="drawer-toggle" aria-expanded={drawer} onclick={()=>drawer=!drawer}>{copy.classes} {drawer?'▴':'▾'}</button>
    <div class="class-links">
      <h2>{copy.classes}</h2>
      {#each [{id:'all',name:copy.allClasses},{id:'unassigned',name:copy.unassigned},...classes.map(item=>({id:String(item.id),name:item.name}))] as item}
        <button class:chosen={filter===item.id} aria-pressed={filter===item.id} disabled={pending} onclick={()=>{filter=item.id;drawer=false;void run(loadQuizzes)}}><span dir="auto">{item.name}</span></button>
      {/each}
      <button onclick={()=>openDialog('create')} disabled={pending}>＋ {copy.createClass}</button>
    </div>
  </aside>
{/if}
<section class="panel">
  <h2>{copy.quizzes}</h2>
  <ErrorMessage code={error} />
  {#if pending}<Skeleton label={copy.waiting}/>{/if}
  {#if account}
    <div class="row">
      {#each classes.filter(item => String(item.id) === filter) as item (item.id)}
        <a href={'/classes/'+item.id}>{copy.classAnalytics}</a>
        <button disabled={pending} onclick={() => openDialog('rename', item)}>{copy.renameClass}</button>
        <button disabled={pending} onclick={() => openDialog('delete', item)}>{copy.deleteClass}</button>
      {/each}
    </div>
  {/if}
  <form class="row" onsubmit={create}>
    <label class="grow">{copy.quizTitle}
      <input bind:value={title} dir="auto" required maxlength="160" />
    </label>
    <button class="primary" disabled={pending || !title.trim()}>{copy.createQuiz}</button>
  </form>
  {#if loaded && !quizzes.length}
    <EmptyState title={copy.noQuizzes}/>
  {:else if quizzes.length}
    <ul class="tile-list">
      {#each quizzes as quiz (quiz.id)}
        <li>
          <div class="quiz-heading"><Badge>{classes.find(item=>item.id===quiz.class_id)?.name??copy.unassigned}</Badge><h3 dir="auto"><a href={'/quizzes/' + quiz.id}>{quiz.title}</a></h3>
          <p class="muted">{copy.lastRun}: {latest[quiz.id]?formatDate(latest[quiz.id]?.starts_at??'',$language):copy.neverRun}</p>
          {#if latest[quiz.id]}<p class="muted">{copy.totalParticipants}: {formatNumber(latest[quiz.id]?.participant_count??0,$language)}</p>{/if}</div>
          <div class="row"><button class="primary" disabled={pending} onclick={()=>quickAction(quiz.id,true)}>{copy.startExam}</button><a href={'/quizzes/'+quiz.id}>{copy.editQuiz}</a><button disabled={pending} onclick={()=>quickAction(quiz.id,false)}>{copy.duplicateQuiz}</button></div>
          {#if account}
            <label>{copy.moveToClass}
              <select value={quiz.class_id === null ? '' : String(quiz.class_id)} disabled={pending}
                onchange={(event) => { const value = event.currentTarget.value; void run(async () => { await api('/quizzes/' + quiz.id + '/class','PUT',{class_id: value ? Number(value) : null}); await loadQuizzes(); }); }}>
                <option value="">{copy.unassigned}</option>
                {#each classes as item (item.id)}<option value={String(item.id)}>{item.name}</option>{/each}
              </select>
            </label>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>
</div>
<dialog bind:this={dialog} class="panel">
  <form onsubmit={saveClass}>
    <h2>{mode === 'create' ? copy.createClass : mode === 'rename' ? copy.renameClass : copy.deleteClass}</h2>
    <ErrorMessage code={error} />
    {#if mode === 'delete'}
      <p>{className}</p><p>{copy.confirmDeleteClass}</p>
    {:else}
      <label>{copy.className}<input bind:value={className} required maxlength="160" /></label>
      {#if mode === 'create'}<label>{copy.classDescription}<textarea bind:value={description} maxlength="2000"></textarea></label>{/if}
    {/if}
    <div class="row">
      <button class="primary" disabled={pending}>{mode === 'delete' ? copy.deleteClass : copy.saveClass}</button>
      <button type="button" onclick={() => dialog.close()} disabled={pending}>{copy.back}</button>
    </div>
  </form>
</dialog>
<style>
  dialog { color: var(--text); max-inline-size: min(92vw, 32rem); }
  .dashboard{display:grid;gap:var(--space-3);align-items:start}
  .with-classes{grid-template-columns:minmax(0,14rem) minmax(0,1fr)}
  .class-sidebar{padding:var(--space-3)}
  .class-links{display:grid;gap:var(--space-2)}
  .class-links button{text-align:start;overflow-wrap:anywhere}
  .class-links .chosen{color:var(--primary);background:var(--primary-soft);border-color:var(--primary)}
  .drawer-toggle{display:none}
  .tile-list{grid-template-columns:repeat(auto-fit,minmax(min(100%,17rem),1fr))}
  .tile-list li{display:grid;align-content:start;gap:var(--space-3);padding:var(--space-3);background:var(--surface);box-shadow:var(--shadow-sm);overflow-wrap:anywhere}
  .quiz-heading p{margin-block:var(--space-1);font-size:var(--font-sm)}
  @media(max-width:48rem){.with-classes{grid-template-columns:minmax(0,1fr)}.drawer-toggle{display:block;width:100%}.class-links{display:none}.expanded .class-links{display:grid;margin-block-start:var(--space-2)}}
</style>
