<script>
  import {onMount} from 'svelte';
  import {api, errorCode} from './api.js';
  import ErrorMessage from './ErrorMessage.svelte';
  import {language, messages} from './preferences.js';

  let copy = $derived(messages[$language]);
  /** @type {import('./api.js').Quiz[]} */
  let quizzes = $state([]);
  let pending = $state(true);
  let loaded = $state(false);
  let error = $state('');
  let title = $state('');

  onMount(() => { void run(async () => {
    quizzes = await api('/quizzes');
    loaded = true;
  }); });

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
      location.assign('/quizzes/' + quiz.id);
    });
  }
</script>

<section class="panel">
  <h2>{copy.quizzes}</h2>
  <ErrorMessage code={error} />
  {#if pending}<p role="status">{copy.waiting}</p>{/if}
  <form class="row" onsubmit={create}>
    <label class="grow">{copy.quizTitle}
      <input bind:value={title} dir="auto" required maxlength="160" />
    </label>
    <button class="primary" disabled={pending || !title.trim()}>{copy.createQuiz}</button>
  </form>
  {#if loaded && !quizzes.length}
    <p class="muted">{copy.noQuizzes}</p>
  {:else if quizzes.length}
    <ul class="tile-list">
      {#each quizzes as quiz (quiz.id)}
        <li><a href={'/quizzes/' + quiz.id} dir="auto">{quiz.title}</a></li>
      {/each}
    </ul>
  {/if}
</section>
