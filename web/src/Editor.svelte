<script>
  import {onMount} from 'svelte';
  import {api, errorCode} from './api.js';
  import ErrorMessage from './ErrorMessage.svelte';
  import {language, messages, formatDate, formatNumber} from './preferences.js';

  /** @type {{id: string}} */
  let {id} = $props();
  let copy = $derived(messages[$language]);
  let path = $derived('/quizzes/' + id);
  /** @type {import('./api.js').QuizDetail | undefined} */
  let quiz = $state();
  /** @type {import('./api.js').Exam[]} */
  let exams = $state([]);
  /** @type {import('./api.js').Settings} */
  let settings = $state({title: '', entry_window_sec: 900, duration_sec: 300, shuffle_questions: false,
    shuffle_choices: false, allow_back: true, require_student_id: false, description: ''});
  let savedSettings = $state('');
  /** @type {number | undefined} */
  let entry = $state(15);
  /** @type {number | undefined} */
  let duration = $state(5);
  /** @type {import('./api.js').QuestionInput | undefined} */
  let draft = $state();
  let editing = $state(0);
  let busy = $state(true);
  let status = $state('');
  let error = $state('');
  let startDescription = $state('');
  let timersValid = $derived([entry, duration].every(value =>
    value !== undefined && Number.isFinite(value) && Math.round(value * 60) >= 1 && value <= 240));
  let settingsInput = $derived({...settings, entry_window_sec: Math.round((entry ?? 0) * 60),
    duration_sec: Math.round((duration ?? 0) * 60)});
  let dirty = $derived(JSON.stringify(settingsInput) !== savedSettings);
  let draftValid = $derived(draft !== undefined && validText(draft.prompt, 2000) &&
    draft.options.every(option => validText(option, 400)) &&
    draft.correct_index !== null && draft.correct_index >= 0 && draft.correct_index < draft.options.length &&
    draft.points !== undefined && Number.isInteger(draft.points) && draft.points >= 0 && draft.points <= 100);

  /** @param {string} value @param {number} limit */
  function validText(value, limit) {
    return value.trim().length > 0 && Array.from(value.trim()).length <= limit && !value.includes('\0');
  }

  /** @param {import('./api.js').Settings} row */
  function showSettings(row) {
    const {title, description, entry_window_sec, duration_sec, shuffle_questions, shuffle_choices, allow_back, require_student_id} = row;
    const fields = {title, description: description ?? '', entry_window_sec, duration_sec, shuffle_questions, shuffle_choices, allow_back, require_student_id};
    settings = fields;
    entry = Number((entry_window_sec / 60).toFixed(4));
    duration = Number((duration_sec / 60).toFixed(4));
    savedSettings = JSON.stringify(fields);
  }

  onMount(() => { void run(async () => {
    const [data, history] = await Promise.all([api(path), api(path + '/exams')]);
    quiz = data;
    showSettings(data);
    exams = history;
  }); });

  /** @param {() => Promise<void>} work */
  async function run(work) {
    busy = true;
    error = '';
    status = '';
    try { await work(); }
    catch (failure) {
      error = errorCode(failure);
      if (error === 'quiz_locked' && quiz) {
        quiz.locked = true;
        draft = undefined;
      }
    } finally { busy = false; }
  }

  /** @param {SubmitEvent} event */
  function saveSettings(event) {
    event.preventDefault();
    void run(async () => {
      const row = await api(path, 'PUT', settingsInput);
      showSettings(row);
      if (quiz) quiz.title = row.title;
      status = 'saved';
    });
  }

  /** @param {import('./api.js').Question} [question] */
  function edit(question) {
    status = '';
    editing = question?.id ?? 0;
    draft = question ? {kind: question.kind, prompt: question.prompt, options: [...question.options],
      correct_index: question.correct_index, points: question.points}
      : {kind: 'single_choice', prompt: '', options: ['', ''], correct_index: null, points: 1};
  }

  /** @param {Event & {currentTarget: HTMLSelectElement}} event */
  function setKind(event) {
    if (!draft) return;
    draft.kind = event.currentTarget.value === 'true_false' ? 'true_false' : 'single_choice';
    draft.options = draft.kind === 'true_false' ? ['true', 'false'] : ['', ''];
    draft.correct_index = null;
  }

  /** @param {number} index */
  function removeOption(index) {
    if (!draft) return;
    draft.options.splice(index, 1);
    if (draft.correct_index === index) draft.correct_index = null;
    else if (draft.correct_index !== null && draft.correct_index > index) draft.correct_index--;
  }

  /** @param {SubmitEvent} event */
  function saveQuestion(event) {
    event.preventDefault();
    void run(async () => {
      if (!quiz || !draft) return;
      const row = await api(path + '/questions' + (editing ? '/' + editing : ''), editing ? 'PUT' : 'POST', draft);
      quiz.questions = editing ? quiz.questions.map(question => question.id === editing ? row : question) : [...quiz.questions, row];
      draft = undefined;
      status = 'saved';
    });
  }

  /** @param {number} index @param {number} direction */
  function move(index, direction) {
    void run(async () => {
      if (!quiz) return;
      const questions = [...quiz.questions];
      const destination = index + direction;
      [questions[index], questions[destination]] = [questions[destination], questions[index]];
      await api(path + '/questions/reorder', 'PUT', {question_ids: questions.map(question => question.id)});
      quiz.questions = questions.map((question, position) => ({...question, position}));
      status = 'saved';
    });
  }

  /** @param {number} questionId */
  function deleteQuestion(questionId) {
    if (!confirm(copy.confirmQuestionDelete)) return;
    void run(async () => {
      await api(path + '/questions/' + questionId, 'DELETE');
      if (quiz) quiz.questions = quiz.questions.filter(question => question.id !== questionId);
      status = 'saved';
    });
  }

  function duplicate() {
    void run(async () => {
      const row = await api(path + '/duplicate', 'POST');
      location.assign('/quizzes/' + row.id);
    });
  }

  function start() {
    startDescription = settings.description ?? '';
    status = 'start_edit';
  }

  function confirmStart() {
    void run(async () => {
      const row = await api(path + '/start-exam', 'POST', {description: startDescription});
      location.assign('/quizzes/' + id + '/exams/' + row.id);
    });
  }

  function deleteQuiz() {
    if (!confirm(copy.confirmQuizDelete)) return;
    void run(async () => {
      await api(path, 'DELETE');
      location.assign('/');
    });
  }

  /** @param {import('./api.js').QuestionInput['kind']} kind @param {string} option */
  const optionText = (kind, option) => kind === 'true_false' ? (option === 'true' ? copy.trueLabel : copy.falseLabel) : option;
</script>

<a class="back-link" href="/">{copy.backToQuizzes}</a>
<ErrorMessage code={error} />
{#if !quiz && busy}<p role="status">{copy.waiting}</p>{/if}
{#if quiz}
  <div class="row editor-header">
    <h1 class="grow" dir="auto">{quiz.title}</h1>
    <button disabled={busy || dirty || !!draft} onclick={duplicate}>{copy.duplicateQuiz}</button>
    <button class="primary" disabled={busy || dirty || !!draft || !quiz.questions.length} onclick={start}>{copy.startExam}</button>
  </div>
  <p class="muted" role="status">
    {busy ? copy.waiting : draft || dirty ? copy.unsaved : status === 'saved' ? copy.saved : copy.changesSaved}
  </p>
  {#if !quiz.questions.length}<p class="muted">{copy.startNeedsQuestion}</p>{/if}
  <div class="editor-grid">
    <section class="panel">
      <h2>{copy.settings}</h2>
      <form onsubmit={saveSettings}>
        <fieldset disabled={busy}>
          <label>{copy.quizTitle}<input dir="auto" bind:value={settings.title} required maxlength="160" /></label>
          <label>{copy.descriptionLabel}<textarea rows="5" dir="auto" bind:value={settings.description} maxlength="2000"></textarea></label>
          <p class="hint">{copy.descriptionHint} · {settings.description?.length ?? 0}/2000</p>
          <label>{copy.entryMinutes}<input type="number" dir="ltr" min="0" max="240" step="any" bind:value={entry} required /></label>
          <label>{copy.durationMinutes}<input type="number" dir="ltr" min="0" max="240" step="any" bind:value={duration} required /></label>
          {#if !timersValid}<p class="notice error">{copy.timerValidation}</p>{/if}
          <label class="check"><input type="checkbox" bind:checked={settings.shuffle_questions} />{copy.shuffleQuestions}</label>
          <label class="check"><input type="checkbox" bind:checked={settings.shuffle_choices} />{copy.shuffleChoices}</label>
          <label class="check"><input type="checkbox" bind:checked={settings.allow_back} />{copy.allowBack}</label>
          <label class="check"><input type="checkbox" bind:checked={settings.require_student_id} />{copy.requireStudentId}</label>
          <button disabled={!dirty || !validText(settings.title, 160) || !timersValid}>{copy.saveSettings}</button>
        </fieldset>
      </form>
      {#if status === 'start_edit'}
        <div class="start-card">
          <h3>{copy.startDescriptionTitle}</h3>
          <label>{copy.descriptionLabel}<textarea rows="6" dir="auto" bind:value={startDescription} maxlength="2000"></textarea></label>
          <p class="hint">{startDescription.length}/2000</p>
          <div class="row"><button class="primary" disabled={startDescription.length > 2000} onclick={confirmStart}>{copy.confirmStart}</button><button onclick={() => { status = ''; }}>{copy.cancel}</button></div>
        </div>
      {/if}
      {#if !quiz.locked}
        <button class="danger spaced" disabled={busy || !!draft} onclick={deleteQuiz}>{copy.deleteQuiz}</button>
      {/if}
      {#if exams.length}
        <h2 class="spaced">{copy.examHistory}</h2>
        <ul class="tile-list">
          {#each exams as exam (exam.id)}
            <li><a href={path + '/exams/' + exam.id}><bdi dir="ltr">{exam.join_code}</bdi> · {formatDate(exam.starts_at, $language)}</a></li>
          {/each}
        </ul>
      {/if}
    </section>
    <section class="panel">
      <div class="row">
        <h2 class="grow">{copy.questions}</h2>
        {#if !quiz.locked}<button disabled={busy || !!draft || quiz.questions.length >= 100} onclick={() => edit()}>{copy.addQuestion}</button>{/if}
      </div>
      {#if quiz.locked}<p class="notice warning">{copy.errors.quiz_locked}</p>{/if}
      {#if draft && !quiz.locked}
        <form class="draft" onsubmit={saveQuestion}>
          <h3>{editing ? copy.editQuestion : copy.addQuestion}</h3>
          <fieldset disabled={busy}>
            <label>{copy.questionType}
              <select value={draft.kind} onchange={setKind}>
                <option value="single_choice">{copy.singleChoice}</option>
                <option value="true_false">{copy.trueFalse}</option>
              </select>
            </label>
            <label>{copy.prompt}<textarea rows="3" dir="auto" bind:value={draft.prompt} required maxlength="2000"></textarea></label>
            <label>{copy.points}<input type="number" dir="ltr" min="0" max="100" bind:value={draft.points} required /></label>
            <fieldset class="options">
              <legend>{copy.markCorrect}</legend>
              {#each draft.options as option, index}
                <div class="row option">
                  <label class="check">
                    <input type="radio" name="correct" checked={draft.correct_index === index}
                      onchange={() => { if (draft) draft.correct_index = index; }} />
                    <span>{copy.option} {formatNumber(index + 1, $language)}</span>
                  </label>
                  {#if draft.kind === 'true_false'}
                    <span>{optionText(draft.kind, option)}</span>
                  {:else}
                    <input class="grow" aria-label={copy.option + ' ' + formatNumber(index + 1, $language)}
                      dir="auto" bind:value={draft.options[index]} required maxlength="400" />
                    {#if draft.options.length > 2}<button type="button" onclick={() => removeOption(index)}>{copy.removeOption}</button>{/if}
                  {/if}
                </div>
              {/each}
            </fieldset>
            {#if draft.kind === 'single_choice' && draft.options.length < 6}
              <button type="button" onclick={() => draft?.options.push('')}>{copy.addOption}</button>
            {/if}
            {#if !draftValid}<p class="muted">{copy.questionValidation}</p>{/if}
            <div class="row">
              <button class="primary" disabled={!draftValid}>{copy.saveQuestion}</button>
              <button type="button" onclick={() => { draft = undefined; }}>{copy.cancel}</button>
            </div>
          </fieldset>
        </form>
      {/if}
      {#if quiz.questions.length}
        <ul class="tile-list">
          {#each quiz.questions as question, index (question.id)}
            <li>
              <h3><bdi>{formatNumber(index + 1, $language)}.</bdi> <bdi dir="auto">{question.prompt}</bdi></h3>
              <ul class="answers">
                {#each question.options as option, optionIndex}
                  <li class:correct={optionIndex === question.correct_index}>
                    <bdi dir="auto">{optionText(question.kind, option)}</bdi>
                    {#if optionIndex === question.correct_index}<span> · {copy.correct}</span>{/if}
                  </li>
                {/each}
              </ul>
              <p class="muted">{copy.points}: {formatNumber(question.points ?? 0, $language)}</p>
              {#if !quiz.locked}
                <div class="row">
                  <button disabled={busy || !!draft} onclick={() => edit(question)}>{copy.editQuestion}</button>
                  <button disabled={busy || !!draft || index === 0} onclick={() => move(index, -1)}>{copy.moveUp}</button>
                  <button disabled={busy || !!draft || index === (quiz?.questions.length ?? 0) - 1} onclick={() => move(index, 1)}>{copy.moveDown}</button>
                  <button class="danger" disabled={busy || !!draft} onclick={() => deleteQuestion(question.id)}>{copy.deleteQuestion}</button>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
      {:else}
        <p class="muted">{copy.noQuestions}</p>
      {/if}
    </section>
  </div>
{/if}

<style>
  .editor-header { margin-block-start: var(--space-3); align-items: center; }
  h1, h2, h3, li { overflow-wrap: anywhere; }
  .editor-grid { display: grid; align-items: start; grid-template-columns: minmax(15rem, 1fr) minmax(0, 2fr); gap: var(--space-4); }
  .editor-grid > section { min-inline-size: 0; }
  fieldset { display: grid; gap: var(--space-2); padding: 0; margin: 0; min-inline-size: 0; border: 0; }
  .check { display: flex; align-items: center; gap: var(--space-2); }
  .check input { min-block-size: auto; accent-color: var(--primary); }
  .options { border: 1px solid var(--border); border-radius: var(--radius); padding: var(--space-2); }
  .option { align-items: center; }
  .draft { border-block: 1px solid var(--border); padding-block: var(--space-3); }
  .answers { padding-inline-start: var(--space-4); }
  .correct { color: var(--success); }
  .spaced { margin-block-start: var(--space-4); }
  .danger { color: var(--error); }
  @media (max-width: 48rem) { .editor-grid { grid-template-columns: 1fr; } }
</style>
