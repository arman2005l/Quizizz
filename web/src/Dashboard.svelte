<script>
  import Skeleton from './lib/ui/Skeleton.svelte';
  import EmptyState from './lib/ui/EmptyState.svelte';
  import {onMount} from 'svelte';
  import {api, errorCode} from './api.js';
  import ErrorMessage from './ErrorMessage.svelte';
  import {language, messages} from './preferences.js';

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

<section class="panel">
  <h2>{copy.quizzes}</h2>
  <ErrorMessage code={error} />
  {#if pending}<Skeleton label={copy.waiting}/>{/if}
  {#if account}
    <div class="row">
      <label class="grow">{copy.classes}
        <select bind:value={filter} onchange={() => run(loadQuizzes)} disabled={pending}>
          <option value="all">{copy.allClasses}</option>
          {#each classes as item (item.id)}<option value={String(item.id)}>{item.name}</option>{/each}
          <option value="unassigned">{copy.unassigned}</option>
        </select>
      </label>
      <button disabled={pending} onclick={() => openDialog('create')}>{copy.createClass}</button>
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
          <a href={'/quizzes/' + quiz.id} dir="auto">{quiz.title}</a>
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
  .tile-list li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-2); }
</style>
