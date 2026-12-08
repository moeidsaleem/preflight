package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/clock"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/telemetry"
)

// Job argument types. Kind strings are stable: they are stored in river_job.
type EscalationSweepArgs struct{}

func (EscalationSweepArgs) Kind() string { return "preflight.escalation_sweep" }

// EscalationCheckArgs is the delayed job scheduled when a step is activated: it fires at the instant a level falls due.
type EscalationCheckArgs struct {
	StepID string `json:"step_id"`
	Level  int    `json:"level"`
}

func (EscalationCheckArgs) Kind() string { return "preflight.escalation_check" }
func (a EscalationCheckArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type RenewalArgs struct{}

func (RenewalArgs) Kind() string { return "preflight.renewal_scan" }

type DelegationExpiryArgs struct{}

func (DelegationExpiryArgs) Kind() string { return "preflight.delegation_expiry" }

type TokenCleanupArgs struct{}

func (TokenCleanupArgs) Kind() string { return "preflight.token_cleanup" }

type NotificationRetryArgs struct{}

func (NotificationRetryArgs) Kind() string { return "preflight.notification_retry" }

// Retrier is the notifier's retry entry point.
type Retrier interface {
	RetryDue(ctx context.Context) (int, error)
}

// Suite owns the River client and the job implementations.
type Suite struct {
	Pool       *pgxpool.Pool
	Clock      clock.Clock
	Escalator  *Escalator
	Renewer    *Renewer
	Delegation *DelegationExpiry
	Cleanup    *Cleanup
	Notifier   Retrier
	Log        *slog.Logger
	// SweepEvery is the safety-net interval of the sweep jobs (default 1 minute).
	SweepEvery time.Duration

	client *river.Client[pgx.Tx]
}

type fnWorker[T river.JobArgs] struct {
	river.WorkerDefaults[T]
	fn func(ctx context.Context, a T) error
}

func (w fnWorker[T]) Work(ctx context.Context, j *river.Job[T]) error {
	ctx, span := telemetry.Tracer().Start(ctx, "job "+j.Kind)
	defer span.End()
	if err := w.fn(ctx, j.Args); err != nil {
		span.RecordError(err)
		return err
	}
	return nil
}

func worker[T river.JobArgs](fn func(ctx context.Context, a T) error) river.Worker[T] {
	return fnWorker[T]{fn: fn}
}

// Migrate installs River's own tables (a separate, versioned schema managed by River).
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	m, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return err
	}
	_, err = m.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

// Start builds the River client and starts it. Stop it with Stop.
func (s *Suite) Start(ctx context.Context) error {
	if s.Log == nil {
		s.Log = slog.Default()
	}
	every := s.SweepEvery
	if every <= 0 {
		every = time.Minute
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, worker(func(ctx context.Context, _ EscalationSweepArgs) error {
		_, err := s.Escalator.Run(ctx, "")
		return err
	}))
	river.AddWorker(workers, worker(func(ctx context.Context, a EscalationCheckArgs) error {
		_, err := s.Escalator.Run(ctx, a.StepID)
		return err
	}))
	river.AddWorker(workers, worker(func(ctx context.Context, _ RenewalArgs) error {
		_, err := s.Renewer.Run(ctx)
		return err
	}))
	river.AddWorker(workers, worker(func(ctx context.Context, _ DelegationExpiryArgs) error {
		_, err := s.Delegation.Run(ctx)
		return err
	}))
	river.AddWorker(workers, worker(func(ctx context.Context, _ TokenCleanupArgs) error {
		_, err := s.Cleanup.Run(ctx)
		return err
	}))
	river.AddWorker(workers, worker(func(ctx context.Context, _ NotificationRetryArgs) error {
		if s.Notifier == nil {
			return nil
		}
		_, err := s.Notifier.RetryDue(ctx)
		return err
	}))
	periodic := func(args river.JobArgs, d time.Duration, id string) *river.PeriodicJob {
		return river.NewPeriodicJob(river.PeriodicInterval(d), func() (river.JobArgs, *river.InsertOpts) { return args, nil }, &river.PeriodicJobOpts{ID: id, RunOnStart: true})
	}
	client, err := river.NewClient(riverpgxv5.New(s.Pool), &river.Config{
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 4}},
		Workers: workers,
		PeriodicJobs: []*river.PeriodicJob{
			periodic(EscalationSweepArgs{}, every, "escalation_sweep"),
			periodic(DelegationExpiryArgs{}, every, "delegation_expiry"),
			periodic(NotificationRetryArgs{}, every, "notification_retry"),
			periodic(RenewalArgs{}, time.Hour, "renewal_scan"),
			periodic(TokenCleanupArgs{}, time.Hour, "token_cleanup"),
		},
		Logger: s.Log,
	})
	if err != nil {
		return fmt.Errorf("river client: %w", err)
	}
	s.client = client
	return client.Start(ctx)
}

func (s *Suite) Stop(ctx context.Context) error {
	if s.client == nil {
		return nil
	}
	return s.client.Stop(ctx)
}

// ScheduleStep enqueues delayed jobs for the instants a step's reminder, escalation and COO escalation fall due.
// Insert is unique by args, so redelivery of the activation event does not duplicate jobs.
func (s *Suite) ScheduleStep(ctx context.Context, stepID string, activated time.Time, sla SLA) error {
	if s.client == nil {
		return fmt.Errorf("jobs not started")
	}
	times := ScheduleTimes(activated, sla)
	for i, at := range times {
		if _, err := s.client.Insert(ctx, EscalationCheckArgs{StepID: stepID, Level: i + 1}, &river.InsertOpts{ScheduledAt: at}); err != nil {
			return err
		}
	}
	return nil
}

// Consumer is the "escalator" bus consumer: on StepActivated it schedules the delayed checks.
func (s *Suite) Consumer() bus.Consumer {
	return bus.Consumer{Name: "escalator", Types: []string{cloudevent.StepActivated}, Handle: func(ctx context.Context, ev cloudevent.Event) error {
		var p cloudevent.StepPayload
		if err := ev.Decode(&p); err != nil {
			return fmt.Errorf("%w: %v", bus.ErrPermanent, err)
		}
		var activated time.Time
		var rem, esc, coo int
		err := s.Pool.QueryRow(ctx, `
SELECT COALESCE(st.activated_at, now()), COALESCE((po.config->>'reminder_hours')::int,-1), COALESCE((po.config->>'escalation_hours')::int,-1), COALESCE((po.config->>'coo_escalation_hours')::int,-1)
FROM approval_steps st JOIN requests r ON r.id = st.request_id
LEFT JOIN policies po ON po.version = COALESCE(r.policy_version, (SELECT max(version) FROM policies))
WHERE st.id = $1`, p.StepID).Scan(&activated, &rem, &esc, &coo)
		if err != nil {
			return err
		}
		return s.ScheduleStep(ctx, p.StepID, activated, SLA{ReminderHours: rem, EscalationHours: esc, COOHours: coo})
	}}
}
