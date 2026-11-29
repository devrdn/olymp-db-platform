// Package app is the composition root: it assembles the Core API from its
// parts, runs its listeners and background jobs, and shuts them down. It is
// the only package that knows about all the others; main keeps only flags and
// exit codes.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/api"
	"github.com/devrdn/olymp-db-platform/backend/internal/archive"
	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/devrdn/olymp-db-platform/backend/internal/auth"
	"github.com/devrdn/olymp-db-platform/backend/internal/clarifications"
	"github.com/devrdn/olymp-db-platform/backend/internal/connector"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/covers"
	"github.com/devrdn/olymp-db-platform/backend/internal/federation"
	"github.com/devrdn/olymp-db-platform/backend/internal/gamedb"
	"github.com/devrdn/olymp-db-platform/backend/internal/gamefile"
	"github.com/devrdn/olymp-db-platform/backend/internal/github"
	"github.com/devrdn/olymp-db-platform/backend/internal/google"
	"github.com/devrdn/olymp-db-platform/backend/internal/health"
	"github.com/devrdn/olymp-db-platform/backend/internal/leaderboard"
	"github.com/devrdn/olymp-db-platform/backend/internal/mailing"
	"github.com/devrdn/olymp-db-platform/backend/internal/microsoft"
	"github.com/devrdn/olymp-db-platform/backend/internal/monitor"
	"github.com/devrdn/olymp-db-platform/backend/internal/participation"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/cache"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/config"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/fanout"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/filestore"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/httpx"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/logging"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/mail"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/metrics"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/password"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/server"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/storage"
	"github.com/devrdn/olymp-db-platform/backend/internal/postgres"
	"github.com/devrdn/olymp-db-platform/backend/internal/profile"
	"github.com/devrdn/olymp-db-platform/backend/internal/provisioning"
	"github.com/devrdn/olymp-db-platform/backend/internal/queryproxy"
	"github.com/devrdn/olymp-db-platform/backend/internal/queryrunner"
	"github.com/devrdn/olymp-db-platform/backend/internal/rbac"
	"github.com/devrdn/olymp-db-platform/backend/internal/recovery"
	"github.com/devrdn/olymp-db-platform/backend/internal/registrations"
	"github.com/devrdn/olymp-db-platform/backend/internal/retention"
	"github.com/devrdn/olymp-db-platform/backend/internal/rpc"
	"github.com/devrdn/olymp-db-platform/backend/internal/settings"
	"github.com/devrdn/olymp-db-platform/backend/internal/showcase"
	"github.com/devrdn/olymp-db-platform/backend/internal/signup"
	"github.com/devrdn/olymp-db-platform/backend/internal/users"
	"github.com/devrdn/olymp-db-platform/backend/internal/workspace"
)

// App is the assembled service: two HTTP listeners over one dependency graph.
type App struct {
	cfg      config.Config
	log      *slog.Logger
	public   *server.Server
	internal *server.Server

	tasks []task
	// workers are stopped once the listeners have drained.
	workers []worker

	// closers run in reverse assembly order on shutdown.
	closers []func()
}

// newMailSender builds the relay client; without SMTP_HOST it is disabled.
func newMailSender(cfg config.Config) (*mail.Sender, error) {
	return mail.New(mail.Config{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.SMTPFrom,
		TLS:      cfg.SMTPTLS,
	})
}

// warnSignupWithoutMail says at start-up that SELF_SIGNUP_ENABLED is on
// while mail is off: no code can reach anyone, so password sign-up does not
// exist and only a first sign-in through an external provider creates
// accounts, which nothing else would tell the operator.
func warnSignupWithoutMail(log *slog.Logger, selfSignup, mailOn bool) {
	if selfSignup && !mailOn {
		log.Warn("SELF_SIGNUP_ENABLED is on but mail is off (SMTP_HOST is empty): password sign-up is not offered, " +
			"and only a first sign-in through a connected external provider creates accounts")
	}
}

// selfServiceMail is the installation's two budgets of mail to addresses
// anyone may type, counted apart so a flood of sign-ups cannot shut
// recovery: sign-up codes and existing-account notices, and reset links.
func selfServiceMail(limiter *auth.Limiter, log *slog.Logger) (signups, recoveries *mailing.Budget) {
	return mailing.NewBudget("signup", mailing.Limits{PerMinute: signup.MailsPerMinute, PerDay: signup.MailsPerDay}, limiter, log),
		mailing.NewBudget("recovery", mailing.Limits{PerMinute: recovery.MailsPerMinute, PerDay: recovery.MailsPerDay}, limiter, log)
}

var (
	_ api.SignInConnector = (*microsoft.Client)(nil)
	_ api.SignInConnector = (*google.Client)(nil)
	_ api.SignInConnector = (*github.Client)(nil)
)

// signInProviders lists the sign-in providers in the order they are offered,
// each with a connector only when it is configured. A connector is assigned
// from a non-nil client only, so a missing one stays a nil interface.
func signInProviders(cfg config.Config) ([]api.SignInProvider, error) {
	secret := cfg.DeviceCookieSecret
	microsoftProvider := api.SignInProvider{
		ID:        users.ProviderMicrosoft,
		States:    connector.NewStateSealer(secret, users.ProviderMicrosoft, nil),
		Variables: []string{"MICROSOFT_CLIENT_ID", "MICROSOFT_CLIENT_SECRET"},
	}
	if cfg.MicrosoftEnabled() {
		client, err := microsoft.New(microsoft.Config{
			ClientID:     cfg.MicrosoftClientID,
			ClientSecret: cfg.MicrosoftClientSecret,
			Tenant:       cfg.MicrosoftTenant,
			HomeTenant:   cfg.MicrosoftHomeTenantID,
			RedirectURL:  cfg.PublicURL + api.CallbackPath(users.ProviderMicrosoft),
		})
		if err != nil {
			return nil, fmt.Errorf("sign-in with Microsoft: %w", err)
		}
		microsoftProvider.Connector = client
	}
	googleProvider := api.SignInProvider{
		ID:        users.ProviderGoogle,
		States:    connector.NewStateSealer(secret, users.ProviderGoogle, nil),
		Variables: []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET"},
	}
	if cfg.GoogleEnabled() {
		client, err := google.New(google.Config{
			ClientID:     cfg.GoogleClientID,
			ClientSecret: cfg.GoogleClientSecret,
			HomeDomain:   cfg.GoogleHomeDomain,
			RedirectURL:  cfg.PublicURL + api.CallbackPath(users.ProviderGoogle),
		})
		if err != nil {
			return nil, fmt.Errorf("sign-in with Google: %w", err)
		}
		googleProvider.Connector = client
	}
	githubProvider := api.SignInProvider{
		ID:        users.ProviderGitHub,
		States:    connector.NewStateSealer(secret, users.ProviderGitHub, nil),
		Variables: []string{"GITHUB_CLIENT_ID", "GITHUB_CLIENT_SECRET"},
	}
	if cfg.GitHubEnabled() {
		client, err := github.New(github.Config{
			ClientID:     cfg.GitHubClientID,
			ClientSecret: cfg.GitHubClientSecret,
			RedirectURL:  cfg.PublicURL + api.CallbackPath(users.ProviderGitHub),
		})
		if err != nil {
			return nil, fmt.Errorf("sign-in with GitHub: %w", err)
		}
		githubProvider.Connector = client
	}
	return []api.SignInProvider{microsoftProvider, googleProvider, githubProvider}, nil
}

// configuredProviderIDs are the providers that have a connector, in order.
func configuredProviderIDs(providers []api.SignInProvider) []string {
	ids := []string{}
	for _, p := range providers {
		if p.Connector != nil {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// mailStore is the outbox table, as the outbox and its dispatcher use it.
type mailStore interface {
	mailing.Queue
	mailing.Store
}

// newMailOutbox returns the outbox requests queue mail in and, with mail on,
// the job that delivers it. With mail off the outbox refuses every message,
// and the only job erases what was queued before mail was turned off.
func newMailOutbox(log *slog.Logger, sender *mail.Sender, store mailStore, perMinute int, recorder metrics.Recorder) (*mailing.Outbox, []task) {
	if !sender.Enabled() {
		return mailing.Disabled(store), []task{expireMail(mailing.NewSweeper(store, log).Sweep)}
	}
	outbox := mailing.NewOutbox(store)
	dispatcher := mailing.NewDispatcher(mailing.DispatcherConfig{
		Store:     store,
		Transport: sender,
		PerMinute: perMinute,
		Counters:  metrics.NewMailCounters(recorder, mailing.KindNames(), mailing.Outcomes()),
		Logger:    log,
	})
	return outbox, []task{deliverMail(dispatcher.Drain, outbox.C())}
}

// tableChunksInMemory is how many chunks of table CSVs the API holds in memory
// at once, across every contest, in buffers it keeps: with
// GAME_UPLOAD_CHUNK_BYTES that is 32 MiB by default and 256 MiB at the
// setting's ceiling. A fifth concurrent chunk is answered
// game_table_data_busy.
const tableChunksInMemory = 4

// New builds the service, failing fast on any unusable dependency or setting
// before a request is accepted.
func New(ctx context.Context, cfg config.Config, version string) (*App, error) {
	log := logging.New(cfg.LogLevel, os.Stdout)
	log.Info("starting core api", "version", version, "env", cfg.Env)

	a := &App{cfg: cfg, log: log}
	ok := false
	// Half-built resources must not leak when a later step fails.
	defer func() {
		if !ok {
			a.close()
		}
	}()

	pool, err := storage.NewPoolWithMaxConns(ctx, cfg.CoreDBDSN, int32(cfg.CoreDBPoolMax)) // #nosec G115 -- config.Load bounds CoreDBPoolMax to [0, maxCoreDBPoolMax], well within int32.
	if err != nil {
		return nil, err
	}
	a.closers = append(a.closers, pool.Close)
	if err := requireRetentionPool(pool.Config().MaxConns); err != nil {
		return nil, err
	}

	cacheBackend, err := cache.New(ctx, cfg.RedisAddr, log)
	if err != nil {
		return nil, err
	}
	a.closers = append(a.closers, func() { _ = cacheBackend.Close() })

	recorder, err := metrics.New(cfg.MetricsBackend, log)
	if err != nil {
		return nil, fmt.Errorf("configure metrics: %w", err)
	}
	log.Info("metrics backend ready", "backend", cfg.MetricsBackend)

	if runner, ok := recorder.(metrics.Runner); ok {
		stop := make(chan struct{})
		a.closers = append(a.closers, func() { close(stop) })
		go runner.Run(stop)
	}

	sender, err := newMailSender(cfg)
	if err != nil {
		return nil, fmt.Errorf("configure mail: %w", err)
	}
	if sender.Enabled() {
		log.Info("mail relay configured", "host", cfg.SMTPHost, "port", cfg.SMTPPort, "tls", cfg.SMTPTLS,
			"from", sender.From(), "max_per_minute", cfg.SMTPMaxPerMinute)
	} else {
		log.Info("mail is off: SMTP_HOST is not set")
	}
	outbox, mailJobs := newMailOutbox(log, sender, postgres.NewMailOutbox(pool), cfg.SMTPMaxPerMinute, recorder)
	texts := mailing.NewTexts(cfg.PublicURL)
	a.tasks = append(a.tasks, mailJobs...)

	// Forwarded headers are believed only from configured proxies (CLAUDE.md
	// rule 9).
	resolver, err := httpx.NewIPResolver(cfg.TrustedProxies)
	if err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}

	a.tasks = append(a.tasks, sweepQueryLog(log, postgres.NewQueryLog(pool).SweepAbandoned))
	participantStore := postgres.NewRegistrations(pool)
	a.tasks = append(a.tasks, participantJobs(func(ctx context.Context, now time.Time) (int, error) {
		return participantStore.CountActive(ctx, now, cfg.DeadlineGrace)
	}, metrics.NewParticipantGauge(recorder))...)

	retentionStore := postgres.NewRetention(pool)
	a.tasks = append(a.tasks, pruneRetention(log,
		underRetentionLock(retentionStore.TryLock, retention.New(retentionStore).Prune),
		metrics.NewRetentionCounters(recorder, retention.TableNames())))

	// Built before provisioning so the reclaim sweep can record what it drops.
	auditRecorder := audit.New(postgres.NewAuditSink(pool))

	// The session store comes first: the monitoring tracker asks it whether a
	// registration's previous session still lives before calling a new one a
	// second device.
	sessions := auth.NewSessionStore(cacheBackend, cfg.SessionTTL).WithMaxLifetime(cfg.SessionMaxLifetime)
	participantTracker := monitor.NewTracker(cacheBackend, postgres.NewMonitor(pool), sessions, log)

	// The participation gate, built once and handed to the console, the
	// answer route, the scheduler and the profile, so none of them can
	// disagree about when a participant's time is up.
	gate := contests.NewGate(cfg.DeadlineGrace)

	// Every participant request, the console's queries included, is admitted
	// by this one module, and every admitted one is reported to the tracker.
	// postgres.Registrations reads the participant and the contest, and the
	// console's game and database with them, in one round trip.
	participants := postgres.NewRegistrations(pool)
	admitter := participation.New(participation.Config{
		Lookup: participants, People: participants, Gate: gate,
		Audit: auditRecorder, UnitOfWork: storage.NewUnitOfWork(pool),
		Watcher: participantTracker,
	})

	var console *queryproxy.Service
	// console, gameAuthoring and gameDatabases stay nil without a game
	// cluster, and their endpoints are then not mounted.
	var gameAuthoring *provisioning.Games
	var gameDatabases *provisioning.Service
	// poolTrigger wakes tendPools early when a contest starts or its roster
	// grows. It stays a true nil interface without a game cluster: a typed
	// nil pointer in an interface is not nil.
	var poolTrigger contests.PoolTrigger

	// Provisioning is optional, so registration runs without a game cluster.
	if cfg.GameProvisionerDSN != "" {
		// Its own statement timeout: CREATE DATABASE … TEMPLATE outlasts the
		// core API's ten seconds (CLAUDE.md rule 15).
		gamePool, err := storage.NewMaintenancePool(ctx, cfg.GameProvisionerDSN, provisionStatementTimeout)
		if err != nil {
			a.close()
			return nil, err
		}
		a.closers = append(a.closers, gamePool.Close)

		cluster, err := gamedb.NewProvisioner(gamePool, cfg.GameProvisionerDSN, cfg.GameAuthorPassword)
		if err != nil {
			a.close()
			return nil, err
		}
		if cluster, err = cluster.WithCopyStrategy(gamedb.CopyStrategy(cfg.CopyStrategy)); err != nil {
			a.close()
			return nil, err
		}
		if cluster, err = cluster.WithBuildTimeout(cfg.GameBuildTimeout); err != nil {
			a.close()
			return nil, err
		}
		if cluster, err = cluster.WithTemplateMaxBytes(cfg.GameTemplateMaxBytes); err != nil {
			a.close()
			return nil, err
		}
		games := postgres.NewGameInstances(pool)
		databases := provisioning.New(games, cluster, auditRecorder, storage.NewUnitOfWork(pool)).
			WithWorkers(cfg.ProvisionWorkers).
			// The same budget as the tender's below, so late registrations
			// cannot keep filling a cluster the tender stopped at.
			WithClusterBudget(cfg.ClusterMaxBytes).
			// A reset is one copy, and gets the bound a copy statement gets.
			WithCopyTimeout(provisionStatementTimeout)
		metrics.WatchProvisioningQueue(recorder, databases.QueueDepth)
		// Coalesces a burst of triggers into one extra tend.
		tender := provisioning.NewTender()
		poolTrigger = tender
		a.tasks = append(a.tasks, tendPools(log, databases, provisioning.PoolLimits{
			Headroom: cfg.PoolDepth, MaxCopies: cfg.PoolMax, MaxClusterBytes: cfg.ClusterMaxBytes,
		}, tender))
		gameDatabases = databases

		gameStores := provisioning.GameStores{
			Builds: games, Dumps: postgres.NewGameUploads(pool), TableData: postgres.NewGameTableData(pool),
		}
		gameAuthoring = provisioning.NewGames(gameStores, cluster, games, postgres.NewContests(pool), storage.NewUnitOfWork(pool)).
			WithAudit(auditRecorder)
		// The build timeout also decides when an unfinished build is dead.
		a.tasks = append(a.tasks, buildGames(log, gameAuthoring.Build, cfg.GameBuildTimeout))

		// Dump uploads are off without GAME_UPLOAD_DIR (ErrUploadsDisabled).
		if cfg.GameUploadDir != "" {
			limits := gamefile.Limits{
				MaxFileBytes:  cfg.GameUploadMaxFileBytes,
				MaxDirBytes:   cfg.GameUploadMaxDirBytes,
				MaxChunkBytes: cfg.GameUploadChunkBytes,
			}
			uploads, err := gamefile.NewStore(cfg.GameUploadDir, limits)
			if err != nil {
				a.close()
				return nil, fmt.Errorf("open the upload directory: %w", err)
			}
			gameAuthoring = gameAuthoring.WithUploads(uploads, limits)

			// The table builder's CSV data gets its own store in a
			// subdirectory: inside GAME_UPLOAD_DIR because only that path is
			// the mounted volume. File and chunk limits are the dump's; the
			// directory budget is its own, so the two stores together do not
			// double what the operator sized.
			//
			// This store buffers its chunks and the dump's streams them. A
			// typed row is written to a table's file from inside a database
			// transaction that holds the contest's row, so a client sending a
			// chunk slowly must not hold that file's lock. Nothing waits on a
			// dump's lock but that dump's own requests.
			tableDir := filepath.Join(cfg.GameUploadDir, "tables")
			tableLimits := gamefile.Limits{
				MaxFileBytes:   cfg.GameUploadMaxFileBytes,
				MaxDirBytes:    cfg.GameUploadTableMaxDirBytes,
				MaxChunkBytes:  cfg.GameUploadChunkBytes,
				BufferedChunks: tableChunksInMemory,
			}
			tableFiles, err := gamefile.NewStore(tableDir, tableLimits)
			if err != nil {
				a.close()
				return nil, fmt.Errorf("open the table data directory: %w", err)
			}
			gameAuthoring = gameAuthoring.WithTableData(tableFiles, tableLimits)

			a.tasks = append(a.tasks, abandonedUploads(log, gameAuthoring, cfg.GameUploadAbandonedAfter))
		}
		// Participant databases are dropped once their contest's grace period
		// has passed, never before.
		a.tasks = append(a.tasks, reclaimInstances(
			log, databases.Reclaim, cfg.GameInstanceGraceMin, metrics.NewGameReclaimCounters(recorder)))
		// Over-quota instances and a nearly full cluster are reported, never
		// acted on: the Query Runner refuses a growing write on its own check.
		a.tasks = append(a.tasks, watchQuotas(log, databases.WatchQuotas,
			metrics.NewGameQuotaMetrics(recorder, cfg.ClusterMaxBytes), quotaWatchTimeout))

		// Without a Query Runner, pools are still stocked but the console is
		// not mounted.
		if cfg.QueryRunnerAddr != "" {
			// Allowed only in development, and logged loudly.
			if cfg.QueryRunnerToken == "" {
				log.Warn("QUERY_RUNNER_TOKEN is not set: calls to the query runner carry no token, " +
					"which only a development runner accepts")
			}
			client, err := rpc.Dial(cfg.QueryRunnerAddr, cfg.QueryRunnerToken)
			if err != nil {
				a.close()
				return nil, err
			}
			a.closers = append(a.closers, func() { _ = client.Close() })

			console = queryproxy.New(
				admitter, participants, databases,
				queryrunner.NewJournalled(client, postgres.NewQueryLog(pool), log),
			).WithPerMinuteDefault(cfg.QueryPerMinute).
				// The schema panel.
				WithSchemas(provisioning.NewSchemaReader(games, cluster).WithLog(log)).
				// Run and Reset refuse once nothing is left to answer
				// (ErrNothingLeftToAnswer); the read endpoints stay open.
				WithAnswerable(postgres.NewAnswerable(pool))
		}
	}

	userRepo := postgres.NewUsers(pool)
	auditTrail := postgres.NewAuditTrail(pool)
	cookies := auth.NewCookieWriter(cfg.CookieSecure)

	// One limiter serves every fixed-window rate limit; each caller
	// namespaces its own subjects.
	limiter := auth.NewLimiter(cacheBackend)

	// The process's one password hasher: the memory limit is sized against
	// exactly one bound on concurrent argon2id runs.
	passwords := password.NewHasher(password.HasherConfig{
		Concurrency: cfg.PasswordHashConcurrency,
		MaxWait:     cfg.PasswordHashMaxWait,
	})
	checkMemoryLimit(log, passwords.Concurrency())

	devices, err := auth.NewDeviceTrust(cfg.DeviceCookieSecret, cfg.DeviceCookieTTL)
	if err != nil {
		return nil, fmt.Errorf("device trust: %w", err)
	}
	authService := auth.NewService(auth.ServiceConfig{
		Users:                        userRepo,
		Sessions:                     sessions,
		Audit:                        auditRecorder,
		Limiter:                      limiter,
		Logger:                       log,
		Passwords:                    passwords,
		MaxAttemptsPerAddress:        cfg.MaxLoginAttemptsPerAddress,
		MaxAttemptsPerAccount:        cfg.MaxLoginAttemptsPerAccount,
		Devices:                      devices,
		MaxAttemptsPerDevice:         cfg.MaxLoginAttemptsPerDevice,
		MaxTrustedAttemptsPerAccount: cfg.MaxTrustedLoginAttemptsPerAccount,
	})
	// The account behind a session, cached briefly so authentication is a
	// cache read. The user service invalidates it on every change, so a block
	// applies on the next request. A zero TTL turns it off.
	var accounts *auth.AccountCache
	if cfg.SessionAccountCacheTTL > 0 {
		accounts = auth.NewAccountCache(cacheBackend, cfg.SessionAccountCacheTTL, log)
	}
	authMiddleware := auth.NewMiddleware(auth.MiddlewareConfig{
		Sessions:   sessions,
		Users:      userRepo,
		Accounts:   accounts,
		Authorizer: rbac.New(postgres.NewContestRoles(pool)),
		Cookies:    cookies,
		Logger:     log,
	})
	installation := settings.NewService(postgres.NewSettings(pool), postgres.NewSettingsImages(pool), auditRecorder, storage.NewUnitOfWork(pool))
	userService := users.NewService(userRepo, auditRecorder, storage.NewUnitOfWork(pool), passwords).
		WithMail(users.Mail{Outbox: outbox, Texts: texts, Settings: installation}).
		WithExternalIdentities(userRepo).
		WithResetLinks(postgres.NewPasswordResets(pool))
	if accounts != nil {
		// Guarded: a nil *AccountCache in an interface is not a nil interface.
		userService.WithAccessCache(accounts)
	}

	// Assigned only when the game cluster exists: a nil pointer in the
	// interface would not be nil, and ExportPackage or Delete would
	// dereference it.
	var packageGames contests.GameSource
	if gameAuthoring != nil {
		packageGames = gameAuthoring
	}
	var draftGames contests.GameDropper
	if gameDatabases != nil {
		draftGames = gameDatabases
	}

	// Read from the core database, so the publish gate refuses a contest
	// without a built game even where no game cluster is configured.
	gameReadiness := postgres.NewGameInstances(pool)

	contestService := contests.NewService(contests.ServiceConfig{
		Contests:      postgres.NewContests(pool),
		Stories:       postgres.NewStories(pool),
		SchemaNotes:   postgres.NewSchemaNotes(pool),
		Questions:     postgres.NewQuestions(pool),
		Managers:      postgres.NewContestManagers(pool),
		Registrations: postgres.NewRegistrations(pool),
		Policies:      postgres.NewSQLPolicies(pool),
		Languages:     postgres.NewLanguages(pool),
		Game:          packageGames,
		GameDatabases: draftGames,
		GameReadiness: gameReadiness,
		Submissions:   postgres.NewSubmissions(pool),
		Sequence:      postgres.NewSequence(pool),
		Rejudge:       postgres.NewRejudge(pool),
		Covers:        postgres.NewCovers(pool),
		Gate:          gate,
		Users:         userRepo,
		Appointees:    userRepo,
		Audit:         auditRecorder,
		UnitOfWork:    storage.NewUnitOfWork(pool),
		Logger:        log,
		// The same default the reclaim sweep uses, so ExtendGrace compares
		// against the grace actually in force.
		DefaultGraceMin: cfg.GameInstanceGraceMin,
		PoolTrigger:     poolTrigger,
	}).WithTrustedDomain(cfg.TrustedEmailDomain)
	if accounts != nil {
		contestService.WithAccessCache(accounts)
	}

	// The scheduler moves contests published → running → finished. It holds
	// the same publish gate as Service.Transition before starting a contest,
	// and reads the audit trail to record a blocked start once, not per tick.
	scheduler := contests.NewScheduler(
		postgres.NewContests(pool),
		postgres.NewStories(pool),
		postgres.NewQuestions(pool),
		postgres.NewRegistrations(pool),
		gameReadiness,
		postgres.NewCovers(pool),
		auditTrail,
		auditRecorder,
		storage.NewUnitOfWork(pool),
		// The same gate, so a contest never finishes while a late answer
		// inside the grace would still be admitted.
		gate,
	).WithPoolTrigger(poolTrigger)
	a.tasks = append(a.tasks, advanceContestSchedule(log, scheduler.Advance))

	// One leaderboard service for the table and the profile, so a report and
	// the table can never disagree.
	board := postgres.NewLeaderboard(pool)
	standings := leaderboard.NewService(leaderboard.Config{
		Contests:     postgres.NewContests(pool),
		Participants: postgres.NewRegistrations(pool),
		Standings:    board,
		Audit:        auditRecorder,
		UnitOfWork:   storage.NewUnitOfWork(pool),
		Reports:      board,
		Questions:    postgres.NewQuestions(pool),
		Snapshots:    storage.NewUnitOfWork(pool),
	})
	// One WatchService for staff monitoring and the participant's profile.
	watch := monitor.NewWatchService(monitor.WatchConfig{
		Store: postgres.NewWatch(pool), Audit: auditRecorder, Marks: cacheBackend,
	})

	// One bound on CSV downloads holding pool connections, shared by every
	// export handler since they draw on one pool.
	exportSlots := api.NewExportSlots(cfg.ExportConcurrency)

	modules := []api.Module{
		api.NewAuthHandler(authService, userService, userRepo, authMiddleware, cookies, log),
		api.NewUsersHandler(userService, userRepo, authService, authMiddleware, log).
			WithMailStatus(api.MailStatus{Enabled: outbox.Enabled(), PerMinute: cfg.SMTPMaxPerMinute}),
		api.NewSettingsHandler(
			installation,
			mailing.NewTester(mailing.TesterConfig{
				Transport: sender,
				Texts:     texts,
				Limiter:   limiter,
				Audit:     auditRecorder,
				Logger:    log,
			}),
			userService, limiter, authMiddleware, log),
		// A rejudge's apply drops the tables it rewrote from this instance's
		// cache; another catches up within its TTL.
		api.NewContestsHandler(contestService, limiter, authMiddleware, log, cfg.DefaultLocale, standings),
		api.NewLeaderboardHandler(standings, limiter, authMiddleware, log, cfg.DefaultLocale),
		api.NewArchiveHandler(archive.NewService(archive.Config{
			Repository: postgres.NewArchive(pool),
			Switch:     installation,
			Stories:    postgres.NewStories(pool),
			Notes:      postgres.NewSchemaNotes(pool),
			Questions:  postgres.NewQuestions(pool),
		}), limiter, authMiddleware, log, cfg.DefaultLocale),
		api.NewResultsHandler(standings, authMiddleware, log).WithExportSlots(exportSlots),
		api.NewAuditHandler(auditTrail, authMiddleware, log),
		api.NewMonitorHandler(watch, limiter, authMiddleware, log).WithExportSlots(exportSlots),
	}
	if console != nil {
		modules = append(modules, api.NewConsoleHandler(console, authMiddleware, log))
	}
	if gameAuthoring != nil {
		gameHandler := api.NewGameHandler(gameAuthoring, gameAuthoring.DumpUploads(), gameAuthoring.TableUploads(),
			gameDatabases, authMiddleware, log, limiter)
		if cfg.GameUploadChunkBytes > 0 {
			// The socket's ceiling equals the domain's chunk limit.
			gameHandler = gameHandler.WithMaxChunkBody(cfg.GameUploadChunkBytes)
			gameHandler = gameHandler.WithMaxTableChunkBody(cfg.GameUploadChunkBytes)
		}
		modules = append(modules, gameHandler)
	}

	// The participant's reads of a running contest need only admission and
	// the read budget, which never touch the game cluster, so they are
	// mounted even without a console. One read budget is shared by the play
	// screen, the clarifications feed and the events channel.
	participant := api.Participation{Admitter: admitter, Reads: participation.NewReads(cfg.PlayReadPerMinute)}
	reader := contests.NewReader(
		postgres.NewStories(pool), postgres.NewSchemaNotes(pool), postgres.NewQuestions(pool),
		postgres.NewAttempts(pool), postgres.NewSequence(pool))
	history := postgres.NewQueryLog(pool)
	answers := api.AnswerRate{Limiter: limiter, PerMinute: cfg.AnswerRatePerMinute}
	workspaces := workspace.NewService(postgres.NewWorkspace(pool), limiter)
	signals := monitor.NewSignals(limiter, postgres.NewMonitor(pool))
	// One export slot per registration across the play screen and profile
	// routes that serve its query log.
	logExports := api.NewSlotPerKey()
	participantHandler := api.NewParticipantHandler(participant, reader, history, contestService, answers, authMiddleware, log, cfg.DefaultLocale).
		WithWorkspace(workspaces).
		WithSignals(signals).
		WithExports(logExports).
		WithExportSlots(exportSlots)
	if console != nil {
		// Only the console's Service has the game cluster behind it; without
		// it the schema panel answers schema_hidden.
		participantHandler = participantHandler.WithDatabaseReset(console).WithSchemas(console)
	}
	modules = append(modules, participantHandler)
	// Answers and announcements reach the participants' open event channels
	// through hints, in this process (internal/platform/fanout).
	hints := fanout.NewHub()
	clarifyService := clarifications.NewService(clarifications.Config{
		Repository: postgres.NewClarifications(pool),
		Contests:   postgres.NewContests(pool),
		Limiter:    limiter,
		Notifier:   hints,
		Audit:      auditRecorder,
		UnitOfWork: storage.NewUnitOfWork(pool),
	})
	modules = append(modules, api.NewClarificationsHandler(clarifyService, participant, authMiddleware, log))
	// ctx.Done() is the shutdown signal Run waits on, so open streams close as
	// draining begins.
	modules = append(modules, api.NewEventsHandler(participant, authMiddleware, log, ctx.Done()).WithHints(hints))
	// The profile reuses standings, watch and the query log rather than
	// reimplementing them.
	modules = append(modules, api.NewProfileHandler(profile.NewService(profile.Config{
		Store:        postgres.NewProfile(pool),
		Contests:     postgres.NewContests(pool),
		Participants: postgres.NewRegistrations(pool),
		Results:      standings,
		Attempts:     watch,
		// Results open the instant the gate stops admitting the participant.
		Gate: gate,
	}), watch, history, limiter, authMiddleware, log, cfg.DefaultLocale).
		WithExports(logExports).
		WithExportSlots(exportSlots))
	// The landing page's reads, unauthenticated and rate-limited by address.
	modules = append(modules, api.NewPublicHandler(
		showcase.NewService(showcase.Config{Repository: postgres.NewShowcase(pool)}),
		limiter, log, cfg.DefaultLocale))
	// The evening event's organizers' list, and its registration form only
	// while the deployment says the event is on.
	registrationsHandler := api.NewRegistrationsHandler(registrations.NewService(registrations.Config{
		Store:      postgres.NewEventRegistrations(pool),
		Accounts:   registrationAccounts{users: userService, hasher: passwords},
		Outbox:     outbox,
		Texts:      texts,
		Settings:   installation,
		Audit:      auditRecorder,
		UnitOfWork: storage.NewUnitOfWork(pool),
	}), limiter, authMiddleware, log)
	if cfg.EventRegistrationEnabled {
		registrationsHandler = registrationsHandler.WithPublicForm()
	}
	modules = append(modules, registrationsHandler)

	warnSignupWithoutMail(log, cfg.SelfSignupEnabled, outbox.Enabled())
	signupMail, recoveryMail := selfServiceMail(limiter, log)
	// Built whatever the switch says, so rows left from before it was turned
	// off are still swept.
	signups := signup.NewService(signup.Config{
		Enabled:    cfg.SelfSignupEnabled,
		Store:      postgres.NewSignups(pool),
		Directory:  userRepo,
		Accounts:   userService,
		Hasher:     passwords,
		Outbox:     outbox,
		Texts:      texts,
		Settings:   installation,
		Limiter:    limiter,
		MailBudget: signupMail,
		UnitOfWork: storage.NewUnitOfWork(pool),
	})
	a.tasks = append(a.tasks, sweepSignups(log, signups.Sweep))
	// Mounts its routes only while the switch and mail are both on.
	modules = append(modules, api.NewSignupHandler(signups, authService, limiter, authMiddleware, cookies, log))

	// Built whatever mail says, so links left from before it was turned off
	// are still swept; the routes exist only while it is on.
	recoveries := recovery.NewService(recovery.Config{
		Store:      postgres.NewPasswordResets(pool),
		Directory:  userRepo,
		Accounts:   userService,
		Hasher:     passwords,
		Outbox:     outbox,
		Texts:      texts,
		Settings:   installation,
		Limiter:    limiter,
		MailBudget: recoveryMail,
		UnitOfWork: storage.NewUnitOfWork(pool),
		PublicURL:  cfg.PublicURL,
		Log:        log,
	})
	a.tasks = append(a.tasks, sweepPasswordResets(log, recoveries.Sweep))
	a.workers = append(a.workers, worker{name: "password-reset-requests", stop: recoveries.Stop})
	modules = append(modules, api.NewRecoveryHandler(recoveries, limiter, log))

	// Each provider mounts its routes only with a connector; a first sign-in
	// creates accounts only while SELF_SIGNUP_ENABLED is on.
	providers, err := signInProviders(cfg)
	if err != nil {
		a.close()
		return nil, err
	}
	modules = append(modules, api.NewExternalSignInHandler(api.ExternalSignIn{
		Providers: providers,
		Accounts: federation.NewService(federation.Config{
			Policy:        federation.Policy{CreateAccounts: cfg.SelfSignupEnabled},
			Store:         userRepo,
			Accounts:      userService,
			PendingLogins: postgres.NewSignups(pool),
		}),
		Auth: authService, Limiter: limiter, Middleware: authMiddleware, Cookies: cookies, Log: log,
		Switches: installation,
	}))
	modules = append(modules, api.NewIntegrationsHandler(api.Integrations{
		Providers: providers, PublicURL: cfg.PublicURL, Switches: installation,
		Middleware: authMiddleware, Log: log,
	}))
	modules = append(modules, api.NewAuthMethodsHandler(api.AuthMethods{
		Signups: signups, Recoveries: recoveries,
		Providers: configuredProviderIDs(providers), Switches: installation,
		TrustedEmailDomain: cfg.TrustedEmailDomain, Log: log,
	}))

	// Covers are not optional: an unwritable directory fails startup, and the
	// same write probe answers /readyz, since a volume can turn read-only
	// later.
	coverFiles, err := filestore.New(cfg.CoverDir)
	if err != nil {
		a.close()
		return nil, fmt.Errorf("open the cover directory: %w", err)
	}
	log.Info("cover storage ready", "dir", coverFiles.Dir())
	a.tasks = append(a.tasks, sweepCoverOrphans(log, covers.NewOrphanSweeper(coverFiles, postgres.NewCovers(pool))))

	modules = append(modules, api.NewCoverHandler(
		covers.NewService(postgres.NewCovers(pool), coverFiles),
		limiter, authMiddleware, log))

	deps := api.Deps{
		Logger:        log,
		Metrics:       recorder,
		Version:       version,
		ClientIPs:     resolver,
		PublicOrigins: cfg.PublicOrigins,
		CacheMode:     cache.Mode(cacheBackend),
		Checkers: []health.Checker{
			storage.NewChecker("core-db", pool),
			storage.NewChecker("cache", cacheBackend),
			storage.NewChecker("covers", coverFiles),
		},
		Modules: modules,
	}

	a.public = server.New("public", cfg.HTTPAddr, api.NewRouter(deps), log)
	a.internal = server.New("internal", cfg.InternalAddr, api.NewInternalRouter(deps), log)

	ok = true
	return a, nil
}

// Run serves until ctx is cancelled, then drains within the shutdown timeout.
// It always releases the app's resources before returning.
func (a *App) Run(ctx context.Context) error {
	defer a.close()

	if err := a.public.Start(); err != nil {
		return fmt.Errorf("start public server: %w", err)
	}
	if err := a.internal.Start(); err != nil {
		_ = a.public.Shutdown(context.Background())
		return fmt.Errorf("start internal server: %w", err)
	}

	// Background jobs stop before the listeners drain, so none writes while
	// the pool is closing.
	jobs, stopJobs := context.WithCancel(ctx)
	var running sync.WaitGroup
	for _, t := range a.tasks {
		running.Add(1)
		go func() {
			defer running.Done()
			runPeriodically(jobs, a.log, t)
		}()
	}

	<-ctx.Done()
	a.log.Info("shutdown signal received")

	stopJobs()
	running.Wait()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.ShutdownTimeout)
	defer cancel()

	// Public listener first, so readiness keeps answering while requests
	// drain.
	publicErr := a.public.Shutdown(shutdownCtx)
	internalErr := a.internal.Shutdown(shutdownCtx)
	// After the listeners, so no request hands over work once they are
	// stopping; before close, which closes the pool they write through.
	stopWorkers(shutdownCtx, a.log, a.workers)

	if publicErr != nil {
		return fmt.Errorf("shut down public server: %w", publicErr)
	}
	if internalErr != nil {
		return fmt.Errorf("shut down internal server: %w", internalErr)
	}

	a.log.Info("core api stopped")
	return nil
}

func (a *App) close() {
	for i := len(a.closers) - 1; i >= 0; i-- {
		a.closers[i]()
	}
	a.closers = nil
}

// ProbeURL derives the liveness URL for the container self-check from the
// internal listener address, defaulting as config.Load does.
func ProbeURL(internalAddr string) string {
	addr := internalAddr
	if addr == "" {
		addr = config.DefaultInternalAddr
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	return "http://" + addr + "/healthz"
}
