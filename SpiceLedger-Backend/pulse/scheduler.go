package pulse

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

// Job names.
const (
	JobBackfill       = "startup_backfill"
	JobMorning        = "morning"
	JobAfternoon      = "afternoon"
	JobRetry          = "delayed_retry"
	JobReconciliation = "reconciliation"
)

// ScheduleInfo describes one cron job for the status API.
type ScheduleInfo struct {
	Name        string     `json:"name"`
	Spec        string     `json:"spec"`
	Description string     `json:"description"`
	Next        *time.Time `json:"next"`
	Prev        *time.Time `json:"prev"`
}

// Scheduler runs Pulse's cron jobs in the configured timezone (Asia/Kolkata by default).
type Scheduler struct {
	cron   *cron.Cron
	syncer *Syncer
	cfg    *Config
	ctx    context.Context

	mu      sync.Mutex
	entries map[string]cron.EntryID
	specs   map[string][2]string
	prev    map[string]time.Time
}

// NewScheduler validates every cron expression up front.
func NewScheduler(ctx context.Context, syncer *Syncer, cfg *Config) (*Scheduler, error) {
	s := &Scheduler{
		cron:    cron.New(cron.WithLocation(cfg.Loc), cron.WithChain(cron.Recover(cron.DefaultLogger))),
		syncer:  syncer,
		cfg:     cfg,
		ctx:     ctx,
		entries: map[string]cron.EntryID{},
		specs:   map[string][2]string{},
		prev:    map[string]time.Time{},
	}
	jobs := []struct {
		name, spec, desc string
		fn               func()
	}{
		{JobMorning, cfg.MorningSync, "Morning auction check (today)", s.checkToday(JobMorning, false)},
		{JobAfternoon, cfg.AfternoonSync, "Afternoon auction check (today)", s.checkToday(JobAfternoon, false)},
		{JobRetry, cfg.RetrySync, "Delayed publication retry (only while today is not fully available)", s.checkToday(JobRetry, true)},
		{JobReconciliation, cfg.ReconciliationSync, "Previous-day reconciliation", s.reconcile},
	}
	for _, j := range jobs {
		name, fn := j.name, j.fn
		id, err := s.cron.AddFunc(j.spec, func() {
			s.mu.Lock()
			s.prev[name] = time.Now().In(cfg.Loc)
			s.mu.Unlock()
			fn()
		})
		if err != nil {
			return nil, fmt.Errorf("invalid cron %s %q: %w", name, j.spec, err)
		}
		s.entries[name] = id
		s.specs[name] = [2]string{j.spec, j.desc}
	}
	return s, nil
}

// Start begins scheduling.
func (s *Scheduler) Start() { s.cron.Start() }

// Stop stops scheduling and waits for running jobs.
func (s *Scheduler) Stop() context.Context { return s.cron.Stop() }

func (s *Scheduler) checkToday(trigger string, onlyIfPending bool) func() {
	return func() {
		today := s.syncer.Today()
		if onlyIfPending {
			o, err := s.syncer.Store.GetObservation(s.ctx, s.syncer.Primary.Name(), today.Format(dateLayout))
			if err == nil && o != nil && o.Availability == AvailAvailable {
				return
			}
		}
		if _, err := s.syncer.Run(s.ctx, trigger, today, today); err != nil {
			s.syncer.Logger.Service().Error().Err(err).Str("trigger", trigger).Msg("sync run")
		}
	}
}

func (s *Scheduler) reconcile() {
	today := s.syncer.Today()
	days := s.cfg.ReconcileDays
	if days < 1 {
		days = 1
	}
	from, to := today.AddDate(0, 0, -days), today.AddDate(0, 0, -1)
	if _, err := s.syncer.Run(s.ctx, JobReconciliation, from, to); err != nil {
		s.syncer.Logger.Service().Error().Err(err).Msg("reconciliation run")
	}
}

// Backfill fetches only the previous N completed days. Ingestion is idempotent, so a restart
// re-runs it without creating duplicates.
func (s *Scheduler) Backfill() error {
	if s.cfg.BackfillDays == 0 {
		return nil
	}
	today := s.syncer.Today()
	_, err := s.syncer.Run(s.ctx, JobBackfill, today.AddDate(0, 0, -s.cfg.BackfillDays), today.AddDate(0, 0, -1))
	return err
}

// Schedules lists jobs with their next/previous execution.
func (s *Scheduler) Schedules() []ScheduleInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []ScheduleInfo{}
	for _, name := range []string{JobMorning, JobAfternoon, JobRetry, JobReconciliation} {
		e := s.cron.Entry(s.entries[name])
		info := ScheduleInfo{Name: name, Spec: s.specs[name][0], Description: s.specs[name][1]}
		if !e.Next.IsZero() {
			n := e.Next.In(s.cfg.Loc)
			info.Next = &n
		} else if e.Schedule != nil {
			n := e.Schedule.Next(time.Now().In(s.cfg.Loc))
			info.Next = &n
		}
		if p, ok := s.prev[name]; ok {
			info.Prev = &p
		}
		out = append(out, info)
	}
	return out
}
