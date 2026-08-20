package app

import (
	"context"
	"fmt"

	"skillflow/internal/audit"
	"skillflow/internal/config"
	"skillflow/internal/deadletter"
	"skillflow/internal/domain"
	"skillflow/internal/logging"
	"skillflow/internal/resource"
	"skillflow/internal/service"
	"skillflow/internal/store/shard"
	"skillflow/internal/store/sqlite"
)

type Container struct {
	DB                *sqlite.DB
	CohortRepo        *sqlite.CohortRepo
	StepRepo          *sqlite.StepRepo
	OperationRepo     *sqlite.OperationRepo
	QualificationRepo *sqlite.QualificationRepo
	IncidentRepo      *sqlite.IncidentRepo
	CallbackRepo      *sqlite.CallbackRepo
	CapacityRepo      *sqlite.CapacityRepo
	FailureRepo       *sqlite.FailureRepo
	AuditRepo         *sqlite.AuditRepo
	ShardRepo         *sqlite.ShardRepo
	ShardWriter       *shard.Writer
	ShardReader       *shard.Reader
	ShardRecovery     *shard.Recovery
	IDGen             *service.IDGen
	Clock             domain.Clock
	IngestSvc         *service.IngestService
	ScheduleSvc       *service.ScheduleService
	ExecuteSvc        *service.ExecuteService
	RescheduleSvc     *service.RescheduleService
	CapacitySvc       *service.CapacityService
	CallbackSvc       *service.CallbackService
	QualificationSvc  *service.QualificationService
	IncidentSvc       *service.IncidentService
	FailureSvc        *service.FailureService
	DeadLetterSvc     *deadletter.Service
	StatsSvc          *service.StatsService
	ResumeSvc         *service.ResumeService
	AuditSvc          *audit.Service
	ResourceSvc       *resource.Service
	Logger            *logging.Logger
	Cfg               *config.Config
}

func NewContainer(ctx context.Context, cfg *config.Config, logger *logging.Logger, clock domain.Clock) (*Container, error) {
	db, err := sqlite.Open(ctx, cfg.Storage.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := db.Migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	cohortRepo := sqlite.NewCohortRepo(db)
	docRepo := sqlite.NewStepRepo(db)
	operationRepo := sqlite.NewOperationRepo(db)
	qualificationRepo := sqlite.NewQualificationRepo(db)
	incidentRepo := sqlite.NewIncidentRepo(db)
	callbackRepo := sqlite.NewCallbackRepo(db)
	capacityRepo := sqlite.NewCapacityRepo(db)
	failureRepo := sqlite.NewFailureRepo(db)
	auditRepo := sqlite.NewAuditRepo(db)
	shardRepo := sqlite.NewShardRepo(db)
	shardWriter := shard.NewWriter(cfg.Storage.ShardDir, clock)
	shardReader := shard.NewReader(cfg.Storage.ShardDir)
	shardRecovery := shard.NewRecovery(cfg.Storage.ShardDir)
	idGen := service.NewIDGen()
	auditSvc := audit.NewService(auditRepo)
	resourceSvc := resource.NewService(resource.NewRepository(db.Conn()), resource.NewAuditAdapter(auditSvc))
	ingestSvc := service.NewIngestService(cohortRepo, docRepo, shardWriter, idGen, clock)
	txRunner := sqlite.NewTxRunner(db)
	deadLetterRepo := sqlite.NewDeadLetterRepo(db, txRunner)
	deadLetterSvc := deadletter.NewService(deadLetterRepo, &deadLetterIDGen{idGen: idGen}, clock)
	burier := &burierAdapter{svc: deadLetterSvc}
	callbackPolicy := buildCallbackRetryPolicy(cfg)
	callbackSvc := service.NewCallbackService(
		callbackRepo, idGen, clock,
		cfg.Callback.Secret, cfg.Callback.MaxRetries,
		cfg.Callback.InitialBackoff, cfg.Callback.MaxBackoff,
		service.NoopCallbackSender{},
	).WithRetryPolicy(callbackPolicy).WithDeadLetter(burier)
	rescheduleSvc := service.NewRescheduleService(cohortRepo, qualificationRepo, callbackSvc, idGen, clock, logger)
	capacitySvc := service.NewCapacityService(capacityRepo, cohortRepo, clock, cfg.Capacity.DailyLimit, cfg.Capacity.MaxQueue)
	scheduleSvc := service.NewScheduleService(cohortRepo, operationRepo, idGen, clock, cfg.Scheduler.ClaimTimeout, cfg.Scheduler.MaxRetries, logger).
		WithDeadLetter(burier).WithRetryPolicy(buildSchedulerRetryPolicy(cfg))
	incidentSvc := service.NewIncidentService(incidentRepo, idGen, clock)
	parser := service.NewMultiFormatParser(shardReader)
	validator := service.NewValidationService()
	executeSvc := service.NewExecuteService(operationRepo, cohortRepo, docRepo, qualificationRepo, incidentSvc, parser, validator, idGen, clock, logger)
	qualificationSvc := service.NewQualificationService(qualificationRepo)
	failureSvc := service.NewFailureService(failureRepo, idGen, clock)
	statsSvc := service.NewStatsService(cohortRepo, operationRepo, qualificationRepo, capacitySvc, failureRepo)
	resumeSvc := service.NewResumeService(cohortRepo, operationRepo, ingestSvc, scheduleSvc, rescheduleSvc, clock, logger)
	return &Container{
		DB: db, CohortRepo: cohortRepo, StepRepo: docRepo, OperationRepo: operationRepo,
		QualificationRepo: qualificationRepo, IncidentRepo: incidentRepo, CallbackRepo: callbackRepo,
		CapacityRepo: capacityRepo, FailureRepo: failureRepo, AuditRepo: auditRepo, ShardRepo: shardRepo,
		ShardWriter: shardWriter, ShardReader: shardReader, ShardRecovery: shardRecovery,
		IDGen: idGen, Clock: clock,
		IngestSvc: ingestSvc, ScheduleSvc: scheduleSvc, ExecuteSvc: executeSvc,
		RescheduleSvc: rescheduleSvc, CapacitySvc: capacitySvc, CallbackSvc: callbackSvc,
		QualificationSvc: qualificationSvc, IncidentSvc: incidentSvc, FailureSvc: failureSvc,
		DeadLetterSvc: deadLetterSvc,
		StatsSvc:      statsSvc, ResumeSvc: resumeSvc, AuditSvc: auditSvc,
		ResourceSvc: resourceSvc,
		Logger:      logger, Cfg: cfg,
	}, nil
}

func (c *Container) Close() error {
	if c.DB != nil {
		return c.DB.Close()
	}
	return nil
}

type readyChecker struct {
	db *sqlite.DB
}

func (r *readyChecker) Ready(ctx context.Context) error {
	return r.db.PingContext(ctx)
}

func (c *Container) ReadyChecker() *readyChecker {
	return &readyChecker{db: c.DB}
}
