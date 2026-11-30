/** @typedef {{ title: string, description?: string, entry_window_sec: number, duration_sec: number, shuffle_questions: boolean, shuffle_choices: boolean, allow_back: boolean, require_student_id: boolean }} Settings */
/** @typedef {Settings & {id: number, class_id: number | null}} Quiz */
/** @typedef {{id: number, name: string, description: string, created_at: string}} Class */
/** @typedef {{kind: 'single_choice' | 'true_false', prompt: string, options: string[], correct_index: number | null, points: number | undefined}} QuestionInput */
/** @typedef {QuestionInput & {id: number, position: number}} Question */
/** @typedef {Quiz & {locked: boolean, questions: Question[]}} QuizDetail */
/** @typedef {Quiz & {quiz_id: number, join_code: string, starts_at: string, entry_ends_at: string, server_time: string, phase: string, participant_count: number, average_percent: number | null}} Exam */
/** @typedef {{exists: boolean, joinable: boolean, title?: string}} ResolvedExam */
/** @typedef {{id:number,prompt:string,options:{id:string,text:string}[],chosen_option_id:string|null,correct_option_id:string,is_correct:boolean,points_earned:number,points_possible:number}} ResultQuestion */
/** @typedef {{score:number,max_score:number,percent:number,questions?:ResultQuestion[]}} StudentReview */
/** @typedef {StudentReview & {id:number,exam_title:string,quiz_title:string,exam_date:string,status:string}} SavedResult */

/** @param {string} path @param {string} [method] @param {unknown} [data] */
export async function api(path, method = 'GET', data) {
  let response;
  try {
    response = await fetch('/api' + path, {
      method,
      ...(data !== undefined && {headers: {'Content-Type': 'application/json'}, body: JSON.stringify(data)}),
    });
  } catch {
    throw new Error('network_error');
  }
  if (response.status === 204) return;
  const result = await response.json().catch(() => null);
  if (!response.ok || result === null) throw new Error(result?.error ?? 'internal_error');
  return result;
}

/** @param {unknown} failure */
export function errorCode(failure) {
  return failure instanceof Error ? failure.message : 'internal_error';
}
