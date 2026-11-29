# Project: Quick Quiz (bilingual: Persian RTL / English LTR)

## 1. Goal
Lightweight, polished exam web app for classrooms. A teacher builds a quiz and gets a join code + QR to show on a projector. Students join on phones via QR/link, enter their name, answer questions ONE AT A TIME, wait until the global time window ends, then see their score plus the correct answers. The teacher gets a panel with scores, names and simple analytics.
Not a Kahoot clone: there is no live question-by-question control by the teacher.

## 2. Stack
- Backend: Go (stdlib net/http routing, pgx, sqlc, goose migrations). Single static binary. No heavy framework.
- DB: PostgreSQL.
- Frontend: Svelte + Vite SPA. No external CDN, fonts or scripts (users are in Iran, international access is unreliable). Self-host all assets, including Vazirmatn (fa) and a clean sans font for English.
- Realtime: SSE only (teacher live panel). No WebSocket.
- Deploy: Ubuntu VPS in Iran. Go binary + PostgreSQL (apt) + systemd + Caddy (apt, automatic HTTPS). NO Docker dependency anywhere (Docker Hub is unreliable from Iran).
- Auth must be pluggable (email/password now; SMS OTP may come later). No Google login in v1 (Google is restricted from Iran).

## 3. Modes: ONE codebase, ONE data model
- Instant mode: no account. Teacher gets a temporary owner-token cookie. quiz.owner_id = NULL, expires_at set. Everything is deleted on "Exit and clear" or by a periodic cleanup goroutine. Teacher can later "claim" the quiz into a new account.
- Account mode: teacher registers (email + password, argon2id), secure HttpOnly SameSite cookie session. Classes, quizzes inside classes, history, analytics.
- Landing page offers two clear entries: "Start quickly (no account)" and "Sign in / Sign up". Students never see this choice; they arrive via QR/link.

## 4. Core concepts
- Quiz (template): title, ordered questions, options, correct answers, points, settings.
- Session (internal term; the UI calls it "exam"): one run of a quiz with a join code (6 random chars, no ambiguous characters like 0/O/1/I), entry_window_sec, duration_sec, starts_at, status.
- Participant: first name, last name, optional student_id / access key, cookie token, started_at, deadline, submitted_at, score.
- Answer: participant, question, response JSONB, is_correct, answered_at.
- options and correct are JSONB so more question types can be added later without schema changes. v1 supports single-choice and true/false.

## 5. Timing rules (server is the only time authority)
- Two teacher-configurable values: entry_window (e.g. 15 min) and per-student duration (e.g. 5 min).
- A student's deadline = their own start time + duration, even if it passes the window end (joins at minute 14 -> finishes by minute 19). No new joins after the window ends.
- Submissions after deadline (+ small grace of a few seconds) are rejected. The client timer is display-only and derived from the server deadline (send server time offset to avoid clock skew).
- Results are released only after: window end + duration (all possible attempts finished). Until then the student sees a waiting screen.

## 6. Integrity / anti-cheat
- Correct answers are NEVER sent to the client before results are released.
- Scoring happens only on the server, in a transaction.
- Teacher options (independent toggles): shuffle question order, shuffle choices within each question, allow going back to previous question. The teacher's original order is always stored. Shuffle is deterministic per participant (seeded) so refresh does not change it.
- Questions are fetched all at once at attempt start (without answers) but DISPLAYED one at a time.
- Each answer is autosaved to the server immediately; refresh or network loss resumes the same attempt via the participant cookie.
- Duplicate names are handled (reject or auto-suffix). Optional student_id / access key blocks repeat entry.
- Rate limiting on join and answer endpoints.

## 7. Student flow
1. Open link/QR. 2. Enter first + last name (optional: student id/key; optional "create an account"). 3. Answer questions one by one with a progress indicator and timer. 4. Finish -> waiting screen until results release. 5. See score + per-question review with correct answers.
Cookie lets them come back and see their result. Retention (instant mode): until the teacher clears the exam OR 24 hours after the exam ends, whichever is first. If the student created an account, their result is copied to their account and kept.

## 8. Teacher panel
- Create/edit quiz and settings (timers, shuffles, back-navigation, optional access keys/student ids).
- Projector page: very large QR + code, live list of joined names (SSE), high contrast, readable from far away.
- Live progress (who joined, who finished).
- Results table (names, scores), CSV export.
- Analytics v1: % correct per question, average, score distribution.
- Account mode: classes, quizzes per class, exam history.

## 9. Design system
- Two themes: light and dark. Default follows system preference, user toggle persisted in localStorage. Implement with CSS variables (design tokens) so every component works in both.
- Light theme: mostly white/near-black and neutral grays, with a small set of accent colors so it feels alive, not sterile.
  - Primary accent: blue (actions, links, focus rings, progress).
  - Success: green (correct answers, finished states).
  - Error: soft red (wrong answers, validation).
  - Warning: amber (timer running low).
- Dark theme: same semantic tokens with dark neutral surfaces (not pure black), slightly lighter accent shades for contrast.
- Meet WCAG AA contrast in both themes.
- Typography: Vazirmatn for Persian, a clean sans for English, loaded from our own server.
- Style: minimal, generous spacing, rounded corners, subtle shadows, smooth but light transitions, clear empty/loading/error states.
- Mobile-first for all student pages. Desktop-first for teacher panel and projector page (but teacher panel must still be usable on a phone).

## 10. Internationalization (fa + en)
- Two languages: Persian (RTL) and English (LTR). Language switcher in the header; choice persisted; default from browser language.
- All UI strings live in translation files (no hardcoded text). Setting the language also sets <html lang> and dir.
- Use CSS logical properties (margin-inline-start, padding-inline-end, etc.) instead of left/right so layouts flip correctly.
- Persian mode: Persian digits and Jalali dates in the teacher panel. English mode: Latin digits and Gregorian dates. Store everything in UTC and in Latin digits in the DB; format only at display time.
- Quiz content (questions/options) is whatever language the teacher writes; each text block should render with correct direction (dir="auto") so mixed Persian/English content displays properly.
- Backend error messages return stable error codes; the frontend translates them.

## 11. Out of scope for v1
Images in questions, multi-answer/essay questions, file import, password reset, multiple teachers per class, Google login, SMS OTP (design auth to allow adding later).

## 12. Quality bar
- Clean structure: cmd/server, internal/{http,store,service,...}, web/, migrations/.
- sqlc for queries, goose for migrations, env-based config, structured logging, graceful shutdown, health endpoint.
- Meaningful tests for timing, shuffle determinism, scoring and result-release logic.
- Makefile (dev, build, migrate, test).
- README with run and deploy steps (systemd unit, Caddyfile, Postgres setup, backup script).
- Final load test with ~50 simulated students submitting around the deadline.
