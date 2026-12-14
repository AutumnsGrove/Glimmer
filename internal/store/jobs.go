package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Job states. The column is unconstrained text on purpose (migration 0001), so the vocabulary lives here.
const (
	JobQueued  = "queued"
	JobRunning = "running"
	JobDone    = "done"
	JobFailed  = "failed"
	// JobCancelled is a job she stopped. It is terminal and it is not a failure: nothing was refused, so the
	// attempt counter and the retry backoff never see it, and asking for the same narration again is a new job
	// that reuses every sentence this one recorded (D10).
	JobCancelled = "cancelled"
)

// ErrJobEnded is a cancel for a job that has already finished. The request is the client's and the answer is
// not a failure of the box, so it is refused rather than forgotten quietly.
var ErrJobEnded = errors.New("that narration has already finished")

// Job is one narrate request: a document, or one chapter of it, in one voice.
type Job struct {
	ID         string
	DocID      string
	State      string
	SpecJSON   string
	Attempts   int
	LastError  string
	Total      int
	Done       int
	CreatedAt  time.Time
	FinishedAt time.Time
	NotBefore  time.Time
}

const jobColumns = `id, doc_id, state, spec_json, attempts, last_error, total, done, created_at, finished_at, not_before`

func scanJob(row interface{ Scan(...any) error }) (Job, error) {
	var j Job
	var created string
	var finished, notBefore sql.NullString
	if err := row.Scan(&j.ID, &j.DocID, &j.State, &j.SpecJSON, &j.Attempts, &j.LastError, &j.Total, &j.Done,
		&created, &finished, &notBefore); err != nil {
		return Job{}, err
	}
	j.CreatedAt = parseStamp(created)
	if finished.Valid {
		j.FinishedAt = parseStamp(finished.String)
	}
	if notBefore.Valid {
		j.NotBefore = parseStamp(notBefore.String)
	}
	return j, nil
}

// EnqueueJob queues a narration, or returns the one already waiting or running for the same document and
// spec with created false. Asking twice for the same thing costs nothing and starts nothing (D11).
func (s *Store) EnqueueJob(ctx context.Context, id, docID, specJSON string, total int, now time.Time) (Job, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, false, fmt.Errorf("begin enqueue: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx,
		`SELECT `+jobColumns+` FROM jobs WHERE doc_id = ? AND spec_json = ? AND state IN (?, ?) LIMIT 1`,
		docID, specJSON, JobQueued, JobRunning)
	switch existing, err := scanJob(row); {
	case err == nil:
		return existing, false, nil
	case !errors.Is(err, sql.ErrNoRows):
		return Job{}, false, fmt.Errorf("look up active job: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO jobs (id, doc_id, state, spec_json, total, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, docID, JobQueued, specJSON, total, Stamp(now)); err != nil {
		return Job{}, false, fmt.Errorf("insert job: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Job{}, false, fmt.Errorf("commit job: %w", err)
	}
	return Job{ID: id, DocID: docID, State: JobQueued, SpecJSON: specJSON, Total: total, CreatedAt: now}, true, nil
}

// ClaimJob takes the oldest queued job that is due, marks it running and returns it, in one statement, so
// two workers cannot take the same one. ok is false when nothing is due.
func (s *Store) ClaimJob(ctx context.Context, now time.Time) (job Job, ok bool, err error) {
	row := s.db.QueryRowContext(ctx,
		`UPDATE jobs SET state = ?, attempts = attempts + 1, claimed_at = ?
		 WHERE id = (SELECT id FROM jobs WHERE state = ? AND (not_before IS NULL OR not_before <= ?)
		             ORDER BY created_at, id LIMIT 1)
		 RETURNING `+jobColumns,
		JobRunning, Stamp(now), JobQueued, Stamp(now))
	job, err = scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, fmt.Errorf("claim job: %w", err)
	}
	return job, true, nil
}

// SetJobProgress records how far a running job has got.
func (s *Store) SetJobProgress(ctx context.Context, id string, done, total int) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE jobs SET done = ?, total = ? WHERE id = ?`, done, total, id); err != nil {
		return fmt.Errorf("record progress of job %s: %w", id, err)
	}
	return nil
}

// FinishJob marks a job done. Finishing is left unconditional: a run that completed in the moment a stop was
// asked for did complete, and `done` of `total` says so honestly.
func (s *Store) FinishJob(ctx context.Context, id string, now time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET state = ?, last_error = '', finished_at = ?, not_before = NULL WHERE id = ?`,
		JobDone, Stamp(now), id); err != nil {
		return fmt.Errorf("finish job %s: %w", id, err)
	}
	return nil
}

// CancelJob stops a job that has not finished: queued or running, and nothing else. The state becomes
// cancelled, which is terminal, so the queue never claims it again, and `last_error` is cleared: a job she
// stopped has no reason, even when an earlier attempt left one behind.
//
// Asking twice costs nothing and answers with the job already cancelled. A job that has already finished is
// ErrJobEnded, with the job, so the caller can say which way it ended. Nothing recorded is removed: the audio
// is a cache entry, and the next request for the same narration reuses all of it.
func (s *Store) CancelJob(ctx context.Context, id string, now time.Time) (Job, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET state = ?, last_error = '', finished_at = ?, not_before = NULL WHERE id = ? AND state IN (?, ?)`,
		JobCancelled, Stamp(now), id, JobQueued, JobRunning)
	if err != nil {
		return Job{}, fmt.Errorf("cancel job %s: %w", id, err)
	}
	// Read back either way: on a change for the state it now has, and on no change for which way it had already
	// ended, which is what tells an idempotent second ask from a refusal.
	job, err := s.Job(ctx, id)
	if err != nil {
		return Job{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 && job.State != JobCancelled {
		return job, ErrJobEnded
	}
	return job, nil
}

// FailJob records why a run did not finish. With a zero retryAt the job is failed for good: the request was
// refused, and running it again would be refused again. Otherwise it goes back to the queue, due at retryAt,
// because the voice boxes being asleep is not the request's fault.
//
// Both forms only touch a job that is still running, so a retry can never put a job she stopped back in the
// queue. A requeue is the direction that spends money, and a stop must not be undone by it.
func (s *Store) FailJob(ctx context.Context, id, reason string, retryAt, now time.Time) error {
	var err error
	if retryAt.IsZero() {
		_, err = s.db.ExecContext(ctx,
			`UPDATE jobs SET state = ?, last_error = ?, finished_at = ? WHERE id = ? AND state = ?`,
			JobFailed, reason, Stamp(now), id, JobRunning)
	} else {
		_, err = s.db.ExecContext(ctx,
			`UPDATE jobs SET state = ?, last_error = ?, not_before = ? WHERE id = ? AND state = ?`,
			JobQueued, reason, Stamp(retryAt), id, JobRunning)
	}
	if err != nil {
		return fmt.Errorf("record failure of job %s: %w", id, err)
	}
	return nil
}

// RequeueRunning puts every job a previous process left running back in the queue and returns how many. It
// runs once, at start, before any worker does: a job that was running when the process died is not running
// now, and the sentences it finished are already in the vault, so running it again loses nothing.
func (s *Store) RequeueRunning(ctx context.Context) (int, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE jobs SET state = ?, not_before = NULL WHERE state = ?`, JobQueued, JobRunning)
	if err != nil {
		return 0, fmt.Errorf("requeue interrupted jobs: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// Job returns one job.
func (s *Store) Job(ctx context.Context, id string) (Job, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	j, err := scanJob(s.readDB().QueryRowContext(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, fmt.Errorf("read job %s: %w", id, err)
	}
	return j, nil
}

// JobsForDocument lists a document's jobs, newest first.
func (s *Store) JobsForDocument(ctx context.Context, docID string) ([]Job, error) {
	return s.jobsFor(ctx, docID, false)
}

// ActiveJobsForDocument lists the jobs a document has waiting or running, newest first. It is what a player asks
// for when it opens a book, so a page that was reloaded finds the narration it was following (#48).
func (s *Store) ActiveJobsForDocument(ctx context.Context, docID string) ([]Job, error) {
	return s.jobsFor(ctx, docID, true)
}

func (s *Store) jobsFor(ctx context.Context, docID string, active bool) ([]Job, error) {
	query := `SELECT ` + jobColumns + ` FROM jobs WHERE doc_id = ?`
	args := []any{docID}
	if active {
		query += ` AND state IN (?, ?)`
		args = append(args, JobQueued, JobRunning)
	}
	jobs, err := s.listJobs(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list jobs of %s: %w", docID, err)
	}
	return jobs, nil
}

// ActiveJobs lists every job in the library that is waiting or running, newest first, with no document
// filter. It is what the shelf asks, one query for every book, so it can say which are being recorded (#48).
func (s *Store) ActiveJobs(ctx context.Context) ([]Job, error) {
	jobs, err := s.listJobs(ctx,
		`SELECT `+jobColumns+` FROM jobs WHERE state IN (?, ?)`, JobQueued, JobRunning)
	if err != nil {
		return nil, fmt.Errorf("list active jobs: %w", err)
	}
	return jobs, nil
}

// listJobs runs a job query on the read pool and returns the rows newest first, ties broken by id.
func (s *Store) listJobs(ctx context.Context, query string, args ...any) ([]Job, error) {
	ctx, cancel := readCtx(ctx)
	defer cancel()
	rows, err := s.readDB().QueryContext(ctx, query+` ORDER BY created_at DESC, id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("read job row: %w", err)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
