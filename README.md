# Quick Quiz

Teachers can create and run quizzes in an account or a temporary workspace.
The English and Persian interface includes a question editor, exam history,
and a projector with a join link, QR code, and entry countdown. The student
link only shows whether the exam is open; it does not start an attempt.

Use Go 1.25 or later, Node.js 22.12 or later, and PostgreSQL 15 or later. Create
a PostgreSQL role and a database owned by it, then set the connection string:

```sh
sudo -u postgres createuser --pwprompt quickquiz
sudo -u postgres createdb --owner=quickquiz quickquiz
export DATABASE_URL='postgres://quickquiz:YOUR_PASSWORD@127.0.0.1:5432/quickquiz'
make migrate
make dev
```

Open the address printed by Vite. The frontend proxies API and health requests to
`127.0.0.1:8080` by default; use `VITE_API_TARGET` to proxy to a different backend.
`make dev` defaults to non-Secure cookies for local HTTP only.

For a local demo, migrate first, then run `APP_ENV=development make seed`.
Sign in as `demo@quickquiz.example` with password `DemoQuiz2026!` to explore
two classes, four quizzes and twelve completed exams. Re-running replaces
only this demo teacher's account and data in the configured database.
The seed command refuses to run without `APP_ENV=development`.

`make test` runs the Go tests. Run `npm ci --prefix web` followed by
`npm run check --prefix web` for frontend checks. Run `make generate` after
changing SQL queries or schema. `make build` emits `bin/quickquiz`, a Go binary
with the frontend and both fonts embedded.

## Try Phase 2

1. After `make migrate` and `make dev`, open the Vite address and select
   **Start quickly (no account)**, or sign in with a teacher account.
2. Enter a quiz title and select **Create quiz**. Set the entry and per-student
   times in minutes, choose the defaults you want, and select **Save settings**.
3. Select **Add question**. Enter a prompt and either two to six single-choice
   options or select **True / false**. Mark one correct answer and select
   **Save question**. Add a second question to try **Move up** or **Move down**.
4. Select **Start exam**. The projector shows the join code, QR, URL,
   countdown and a polled joined count. Open the join URL in a
   private window to see the open state. To scan from a phone on the same
   network, run with `make dev VITE_HOST=0.0.0.0` and open Vite's network
   address on the teacher device before starting the exam. The QR uses the
   address in the teacher's browser.
5. Select **Close entry early** and refresh the student page to see the
   closed state. Replace the code with `000000` to see the missing state.
6. In two browsers or phones, open the join URL. Enter distinct names, start,
   refresh during the attempt, answer, and submit. A second browser verifies
   duplicate-name rejection.
7. Go **Back to quiz**. Settings remain editable; questions are locked.
   Use **Duplicate quiz** to make an editable copy. **Exam history** reopens
   a projector page.

## Phase 2 API

All routes below use the current owner's cookie except public code resolution.
An unauthenticated teacher request returns `401 owner_required`; an ID
outside the current workspace returns `404 not_found`. Errors use
`{"error":"code"}`.

| Method and path | Behavior |
| --- | --- |
| `GET /api/quizzes` | List owned quizzes. |
| `POST /api/quizzes` | Create a quiz; `{"title":"Example"}` uses defaults. |
| `GET /api/quizzes/{quiz}` | Get settings, lock state and ordered questions. |
| `PUT /api/quizzes/{quiz}` | Replace title and default settings. |
| `DELETE /api/quizzes/{quiz}` | Delete a quiz that has never run. |
| `POST /api/quizzes/{quiz}/duplicate` | Copy settings and questions, with new IDs and no exams. |
| `POST /api/quizzes/{quiz}/questions` | Append a question. |
| `PUT /api/quizzes/{quiz}/questions/{question}` | Replace question content. |
| `DELETE /api/quizzes/{quiz}/questions/{question}` | Delete a question. |
| `PUT /api/quizzes/{quiz}/questions/reorder` | Set zero-based positions atomically using `{"question_ids":[2,1]}` containing every current question ID once. |
| `POST /api/quizzes/{quiz}/start-exam` | Start immediately and return the exam snapshot and code. |
| `GET /api/quizzes/{quiz}/exams` | List runs newest first. |
| `GET /api/quizzes/{quiz}/exams/{exam}` | Read one exam with server time, entry cutoff and phase. |
| `POST /api/quizzes/{quiz}/exams/{exam}/close` | End entry early; the per-student time remains unchanged. |
| `GET /api/quizzes/{quiz}/exams/{exam}/participants` | Owner-checked participant statuses, scores, and summary. |
| `POST /api/quizzes/{quiz}/exams/{exam}/release` | Release results immediately and finalize all attempts. |
| `GET /api/join/{code}` | Public, case insensitive and rate limited; returns only `exists`, `joinable`, and `title` if found. |
| `POST /api/exams/{code}/join` | Join during entry and set the participant cookie. |
| `GET /api/exams/{code}/state` | Resume participant state and timer metadata. |
| `POST /api/exams/{code}/start` | Idempotently start and return questions without answers. |
| `POST /api/exams/{code}/answers` | Idempotent answer upsert by stable option ID. |
| `POST /api/exams/{code}/submit` | Idempotent submission with lazy expiry finalization. |
| `GET /api/exams/{code}/results` | Cookie-authenticated score and per-question review after release. |

Quiz settings include an optional plain-text `description` (up to 2,000
characters). `POST /api/quizzes/{quiz}/start-exam` accepts an optional
`{"description":"..."}` override; the normalized value is snapshotted into
that exam and is shown to students on the rules screen only.

Quiz writes use `title`, `entry_window_sec`, `duration_sec`,
`shuffle_questions`, `shuffle_choices`, `allow_back`, and
`require_student_id`. Timers accept 1–14,400 seconds. The defaults are
15 minutes to join, 5 minutes per student, and backtracking enabled.
Titles are limited to 160 characters. Question writes use `kind`
(`single_choice` or `true_false`), `prompt` (up to 2,000 characters),
`options` (each up to 400 characters), a zero-based `correct_index`,
and `points` (0–100, defaults to 1). True/false uses the canonical
options `["true","false"]`; the UI translates them. A quiz holds up to
100 questions.

An exam permanently locks question mutations and quiz deletion
(`409 quiz_locked`) so its original questions remain available. Exam
settings and titles are snapshotted. Entry includes the start instant and
excludes the cutoff instant. After entry closes, the exam remains in
progress for its snapshotted duration, then awaits results. Phase 2
does not write a results release timestamp. Instant rows inherit their
workspace's existing expiry; scheduled cleanup and **Exit and clear**
cascade to exams and questions. Public resolution allows 120 requests
per minute per connection peer and 1,800 per server process; clients
behind a reverse proxy share its peer limit.

Migration `00002_exam_snapshots.sql` adds and backfills session snapshots
and stores the effective entry cutoff, instant expiry, and optional
release time. It uses the existing ownership and cascade relationships.
Run the full database integration suite with
`TEST_DATABASE_URL="$DATABASE_URL" make test`. The database role needs
permission to create a temporary test schema; the suite drops that
schema when it finishes.

### Classes, history and saving instant work

Account teachers can create, rename and delete classes on the dashboard.
Use the class filter to view all quizzes, one class or unassigned quizzes.
Moving a quiz changes only its class; deleting a class leaves its quizzes
unassigned. Open a quiz to find its exam history, participant counts and
average percentage (shown when scores are available).

In instant mode, choose **Save my current work**, then register or sign in
with the checkbox selected. All current quizzes and their exam history
are added to the account, including any existing account data. The
temporary workspace token is retired and the saved work no longer expires.

The class API uses `GET/POST /api/classes`, `PUT /api/classes/{id}`,
`DELETE /api/classes/{id}?confirm=true`, and
`PUT /api/quizzes/{id}/class` with a nullable `class_id`.
Filter quizzes with `?class=all`, `?class=unassigned` or a class ID.
Login and registration accept `save_current_work: true` to claim the
workspace identified by the browser's instant cookie.

### Class analytics

Select a class on the teacher dashboard and open **Class analytics**.
The overview, exam trend, student roster and hardest questions use finalized
attempts only (including did-not-start attempts with a zero score). Exam
summaries are ordered by start date, with exam ID breaking ties. The overall
average is weighted by attempts; participation is finalized attempts per exam.
Missed exams are those without a matching finalized attempt.

Student IDs take precedence. Attempts without IDs are grouped by normalized
name and marked approximate; they are not merged into ID-based groups even
if the names match. Question difficulty includes unanswered questions in the
denominator and combines repeated exams of the same quiz question.
Export the full roster as a UTF-8 CSV from the Students section.

The account-only endpoints are `GET /api/teacher/classes/{id}/analytics`
and `GET /api/teacher/classes/{id}/export.csv`.

### Optional student accounts

Students can join without signing in. Choose the optional account checkbox
when joining, or save the attempt from the waiting or result screen. Register
or sign in with a student account; the browser's participant cookie proves
which attempt can be linked. An attempt can be linked to only one account.

Visit `/student` to sign in, see saved results and their complete question
review, or delete a result or the account. Saved results appear only after
release and remain available after the original exam or workspace is deleted.
Deleting a saved result does not recreate it on subsequent visits. Deleting
the student account removes its saved results and unlinks its attempts.
Teacher and student accounts use distinct role-checked sessions and the
same password hashing; an email belongs to one account.

Student endpoints: `POST /api/student/auth/register`, `POST /api/student/auth/login`
(optional `link_code`), `POST /api/student/auth/logout`, `GET /api/student/owner`,
`POST /api/exams/{code}/link`, `GET /api/student/results`,
`GET/DELETE /api/student/results/{id}`, and `DELETE /api/student/account`.

| Environment variable | Default |
| --- | --- |
| `DATABASE_URL` | Required |
| `ADDR` | `:8080`; bind to loopback behind Caddy |
| `COOKIE_SECURE` | `true`; keep enabled behind HTTPS |
| `SESSION_TTL` | `720h` |
| `TEMP_OWNER_TTL` | `24h` |
| `LOG_LEVEL` | `info` |

For an Ubuntu VPS, install PostgreSQL and Caddy using apt, create the database
as above, and run the migrations before starting the service. Copy the built
binary to `/usr/local/bin/quickquiz`, create a dedicated `quickquiz` system
user, and put `DATABASE_URL` and `ADDR=127.0.0.1:8080` in
`/etc/quickquiz.env` (root-owned, mode `0600`). Use this systemd unit:

```ini
[Unit]
Description=Quick Quiz
After=network.target postgresql.service

[Service]
User=quickquiz
EnvironmentFile=/etc/quickquiz.env
ExecStart=/usr/local/bin/quickquiz
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

Save it as `/etc/systemd/system/quickquiz.service`, run
`sudo systemctl daemon-reload` and `sudo systemctl enable --now quickquiz`.
Configure Caddy with your domain, then reload it:

```caddyfile
quiz.example.com {
    reverse_proxy 127.0.0.1:8080 {
        flush_interval -1
    }
}
```

The projector receives live updates through the owner-authenticated SSE endpoint
`GET /api/teacher/exams/{id}/events`. Each connection starts with a snapshot;
subsequent messages describe participant and exam changes. EventSource reconnects
automatically and the projector polls the snapshot endpoint while disconnected.
Keep proxy buffering disabled (`flush_interval -1`) so events and heartbeats
reach browsers immediately. The hub is in memory and requires a single server instance.

Check `/healthz` through Caddy. For a periodic database backup, run the
following from a scheduled job with `DATABASE_URL` set and a private, writable
backup directory:

```sh
umask 077
pg_dump --dbname="$DATABASE_URL" --format=custom --file="/var/backups/quickquiz/$(date -u +%Y%m%dT%H%M%SZ).dump"
```

## Phase 3 student flow

Phase 3 ends at the submitted/waiting screen. Scoring, results, SSE, and
classes remain Phase 4/5 work. The participant cookie is scoped by join code.

Phase 3.5 adds an optional plain-text exam description. Teachers can save a
default on the quiz and adjust it when starting a particular exam; the snapshot
shown to students does not change if the quiz default is edited later. Empty or
whitespace-only descriptions are stored as null, line endings are normalized,
and descriptions are limited to 2,000 characters.

Phase 4 scores answers during locked, idempotent finalization. Results release
at the effective entry cutoff plus the exam duration, or immediately when the
teacher uses the release endpoint. Unstarted participants become
`did_not_start` at release. Instant-mode data is retained through release plus
24 hours; account-mode retention is unchanged.

Manual checks: use two browsers or phones; join with distinct names, start,
refresh mid-exam, disable and restore the network during an answer, clear the
cookie, and inspect the Network tab to verify no correct answer is present.
Try Arabic/Persian name variants (`ی/ي`, `ک/ك`), join at the last second of the
entry window, and refresh after the personal deadline. The default answer grace
is three seconds.

For Phase 3.5 specifically, save a quiz description, start an exam, edit the
quiz default, and confirm the already-started exam still shows its original
text. Start another exam with an override, try more than 2,000 characters,
and verify `description_too_long`; submit whitespace-only text and confirm the
student rules card is hidden. `GET /api/join/{code}` must never contain the
description, while the cookie-authenticated state response does.

Phase 4 end-to-end checks: finish early and wait for the release countdown;
close the browser and return with the same cookie; refresh on the result page;
release results while another student is mid-exam; request `/results` before
release in the Network tab and confirm `results_not_ready`; and join one
student who never starts to verify `did_not_start` after release.
