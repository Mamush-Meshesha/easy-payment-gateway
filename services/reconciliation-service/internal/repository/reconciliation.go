package repository

import (
	"context"
	"errors"
	"payment-gateway/reconciliation-service/internal/domain"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type ReconciliationRepositoryImpl struct {
	db *gorm.DB
}

func NewReconciliationRepository(db *gorm.DB) domain.ReconciliationRepository {
	return &ReconciliationRepositoryImpl{db: db}
}

func (r *ReconciliationRepositoryImpl) CreateStatement(ctx context.Context, statement *domain.ReconciliationStatement) error {
	err := r.db.WithContext(ctx).Create(statement).Error
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // Unique violation
			return domain.ErrDuplicateStatement
		}
		return err
	}
	return nil
}

func (r *ReconciliationRepositoryImpl) CreateJob(ctx context.Context, job *domain.ReconciliationJob) error {
	return r.db.WithContext(ctx).Create(job).Error
}

// UpdateJob writes a job's progress only; the engine holds a partial job, so a
// full Save would wipe its statement link and creation time.
func (r *ReconciliationRepositoryImpl) UpdateJob(ctx context.Context, job *domain.ReconciliationJob) error {
	return r.db.WithContext(ctx).Model(&domain.ReconciliationJob{}).Where("id = ?", job.ID).Updates(map[string]any{
		"status":            job.Status,
		"total_records":     job.TotalRecords,
		"matched_records":   job.MatchedRecords,
		"exception_records": job.ExceptionRecords,
		"updated_at":        time.Now(),
	}).Error
}

func (r *ReconciliationRepositoryImpl) CreateException(ctx context.Context, exception *domain.ReconciliationException) error {
	return r.db.WithContext(ctx).Create(exception).Error
}

func (r *ReconciliationRepositoryImpl) ResolveException(ctx context.Context, action *domain.ReconciliationExceptionAction) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&domain.ReconciliationException{}).
			Where("id = ? AND status = ?", action.ExceptionID, domain.ExceptionStatusUnresolved).
			Update("status", domain.ExceptionStatusResolved)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			var n int64
			if err := tx.Model(&domain.ReconciliationException{}).Where("id = ?", action.ExceptionID).Count(&n).Error; err != nil {
				return err
			}
			if n == 0 {
				return domain.ErrExceptionNotFound
			}
			return domain.ErrAlreadyResolved
		}
		return tx.Create(action).Error
	})
}

func (r *ReconciliationRepositoryImpl) jobSummaries(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Table("reconciliation_jobs AS j").
		Select("j.id, j.status, j.total_records, j.matched_records, j.exception_records, j.created_at, j.updated_at, s.file_name, s.provider_id, s.uploaded_at").
		Joins("JOIN reconciliation_statements AS s ON s.id = j.statement_id")
}

func (r *ReconciliationRepositoryImpl) GetJobs(ctx context.Context, limit, offset int) ([]domain.JobSummary, error) {
	jobs := []domain.JobSummary{}
	err := r.jobSummaries(ctx).Order("j.created_at DESC, j.id").Limit(limit).Offset(offset).Scan(&jobs).Error
	return jobs, err
}

func (r *ReconciliationRepositoryImpl) GetJob(ctx context.Context, id uuid.UUID) (*domain.JobSummary, error) {
	var jobs []domain.JobSummary
	if err := r.jobSummaries(ctx).Where("j.id = ?", id).Limit(1).Scan(&jobs).Error; err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return nil, domain.ErrJobNotFound
	}
	return &jobs[0], nil
}

func (r *ReconciliationRepositoryImpl) GetExceptions(ctx context.Context, jobID uuid.UUID, status string, limit, offset int) ([]domain.ExceptionView, error) {
	out := []domain.ExceptionView{}
	q := r.db.WithContext(ctx).Model(&domain.ReconciliationException{}).Where("job_id = ?", jobID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Order("created_at, id").Limit(limit).Offset(offset).Scan(&out).Error; err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(out))
	for _, e := range out {
		if e.Status == domain.ExceptionStatusResolved {
			ids = append(ids, e.ID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	var actions []domain.ReconciliationExceptionAction
	if err := r.db.WithContext(ctx).Where("exception_id IN ? AND action = ?", ids, domain.ActionResolved).
		Order("created_at").Find(&actions).Error; err != nil {
		return nil, err
	}
	latest := make(map[uuid.UUID]*domain.Resolution, len(actions))
	for _, a := range actions {
		latest[a.ExceptionID] = &domain.Resolution{ResolvedBy: a.ResolvedBy, Reason: a.ResolutionReason, Reference: a.ResolutionReference, At: a.CreatedAt}
	}
	for i := range out {
		out[i].Resolution = latest[out[i].ID]
	}
	return out, nil
}
