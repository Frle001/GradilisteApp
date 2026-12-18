package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"github.com/gradiliste/api/handlers"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
	"github.com/gradiliste/api/routes"
	"github.com/gradiliste/api/services"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment")
	}

	LoadConfig()

	db, err := InitDB()
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// ── Storage service ───────────────────────────────────────────────────────
	var storageSvc services.StorageService
	switch Config.UploadStorageDriver {
	case "s3":
		s3Svc, err := services.NewS3StorageService(
			Config.S3Endpoint,
			Config.S3AccessKeyID,
			Config.S3SecretKey,
			Config.S3Region,
			Config.S3Bucket,
			Config.S3PublicBaseURL,
			Config.S3UsePathStyle,
		)
		if err != nil {
			log.Fatalf("Failed to initialize S3 storage: %v", err)
		}
		storageSvc = s3Svc
	default:
		if err := os.MkdirAll(Config.LocalUploadDir, 0755); err != nil {
			log.Fatalf("Failed to create local upload dir %q: %v", Config.LocalUploadDir, err)
		}
		storageSvc = services.NewLocalStorageService(Config.LocalUploadDir)
	}

	// ── Dependency injection ──────────────────────────────────────────────────
	auditRepo := repositories.NewAuditRepository(db)
	userRepo := repositories.NewUserRepository(db)
	empRepo := repositories.NewEmployeeRepository(db)
	assetRepo := repositories.NewEmployeeAssetRepository(db)
	empSvc := services.NewEmployeeService(db, empRepo, assetRepo, auditRepo, userRepo, HashPassword)
	empHandler := handlers.NewEmployeeHandler(empSvc)

	projRepo := repositories.NewProjectRepository(db)
	projSvc := services.NewProjectService(db, projRepo, auditRepo)
	projHandler := handlers.NewProjectHandler(projSvc)

	matRepo := repositories.NewProjectMaterialRepository(db)
	importRepo := repositories.NewImportJobRepository(db)
	matSvc := services.NewProjectMaterialService(db, matRepo, importRepo, auditRepo, projRepo)
	matHandler := handlers.NewProjectMaterialHandler(matSvc)

	drRepo := repositories.NewDailyReportRepository(db)
	rmeRepo := repositories.NewReportMaterialEffectsRepository(db)

	attachRepo := repositories.NewDailyReportAttachmentsRepository(db)
	attachSvc := services.NewDailyReportAttachmentsService(attachRepo, storageSvc)
	attachHandler := handlers.NewDailyReportAttachmentsHandler(attachSvc)

	reportsRepo := repositories.NewReportsRepository(db)
	reportsSvc := services.NewReportsService(reportsRepo)
	reportsHandler := handlers.NewReportsHandler(reportsSvc)

	invRepo := repositories.NewInventoryRepository(db)
	invSvc := services.NewInventoryService(db, invRepo)
	invHandler := handlers.NewInventoryHandler(invSvc)

	whRepo := repositories.NewWorkerHoursRepository(db)

	mhRepo := repositories.NewManagementHoursRepository(db)
	mhSvc := services.NewManagementHoursService(mhRepo)
	mhHandler := handlers.NewManagementHoursHandler(mhSvc)

	scheduleRepo := repositories.NewScheduleRepository(db)
	scheduleSvc := services.NewScheduleService(db, scheduleRepo)
	scheduleHandler := handlers.NewScheduleHandler(scheduleSvc)

	caRepo := repositories.NewCompanyAssetsRepository(db)
	caSvc := services.NewCompanyAssetsService(caRepo)
	caHandler := handlers.NewCompanyAssetsHandler(caSvc)

	empDocRepo := repositories.NewDocumentationRepository(db)
	empDocSvc := services.NewDocumentationService(empDocRepo, storageSvc)
	empDocHandler := handlers.NewDocumentationHandler(empDocSvc)

	financeRepo := repositories.NewFinanceRepository(db)
	financeSvc := services.NewFinanceService(financeRepo, storageSvc)
	financeHandler := handlers.NewFinanceHandler(financeSvc)

	analyticsRepo := repositories.NewAnalyticsRepository(db)
	analyticsSvc := services.NewAnalyticsService(analyticsRepo)
	analyticsHandler := handlers.NewAnalyticsHandler(analyticsSvc)

	coldOpsRepo := repositories.NewColdOpsRepository(db)
	coldOpsSvc := services.NewColdOpsService(coldOpsRepo)
	coldOpsHandler := handlers.NewColdOpsHandler(coldOpsSvc)

	revenueRepo := repositories.NewRevenueRepository(db)
	revenueSvc := services.NewRevenueService(revenueRepo)
	revenueHandler := handlers.NewRevenueHandler(revenueSvc)

	docRepo := repositories.NewProjectDocumentsRepository(db)
	docSvc := services.NewProjectDocumentsService(docRepo, storageSvc)

	folderRepo := repositories.NewProjectFoldersRepository(db)
	docHandler := handlers.NewProjectDocumentsHandler(docSvc, folderRepo)

	folderUploadSvc := services.NewFolderUploadService(db, docRepo, folderRepo, storageSvc)
	folderHandler := handlers.NewFolderUploadHandler(folderUploadSvc, folderRepo, docRepo)

	warehouseRepo := repositories.NewWarehouseRepository(db)
	warehouseSvc := services.NewWarehouseService(db, warehouseRepo, invRepo)
	warehouseHandler := handlers.NewWarehouseHandler(warehouseSvc)

	overrideRepo := repositories.NewPermissionOverrideRepository(db)
	permEval := permissions.NewEvaluator(overrideRepo, projRepo, nil, nil)
	permSvc := services.NewPermissionManagementService(db, overrideRepo, empRepo, projRepo, auditRepo, permEval)
	permHandler := handlers.NewPermissionHandler(permSvc)

	drSvc := services.NewDailyReportService(db, drRepo, auditRepo, rmeRepo, permEval)
	drHandler := handlers.NewDailyReportHandler(drSvc)

	whSvc := services.NewWorkerHoursService(whRepo, auditRepo, permEval)
	whHandler := handlers.NewWorkerHoursHandler(whSvc)

	mpRepo := repositories.NewMaterialPurchasesRepository(db)
	mpSvc := services.NewMaterialPurchasesService(mpRepo, auditRepo, storageSvc, permEval)
	mpHandler := handlers.NewMaterialPurchasesHandler(mpSvc)

	// ── Router ────────────────────────────────────────────────────────────────
	if Config.Env != "development" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(RequestIDMiddleware())
	router.Use(StructuredLogMiddleware())
	router.Use(CORSMiddleware())

	// Root-level health check — used by load balancers and cloud platforms.
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// api carries the standard 10 MB body limit for all routes.
	api := router.Group("/api", BodySizeLimitMiddleware(Config.MaxUploadSizeMB<<20))

	// ── Liveness + readiness ──────────────────────────────────────────────────
	api.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "env": Config.Env, "version": Config.AppVersion})
	})

	api.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()

		dbStatus := "ok"
		if err := GetDB().Ping(ctx); err != nil {
			slog.Error("readiness: db ping failed", "error", err)
			dbStatus = "error"
		}

		storageStatus := "ok"
		if err := storageSvc.CheckHealth(ctx); err != nil {
			slog.Warn("readiness: storage check failed", "error", err)
			storageStatus = "unavailable"
		}

		status := "ready"
		httpStatus := http.StatusOK
		if dbStatus != "ok" {
			status = "not_ready"
			httpStatus = http.StatusServiceUnavailable
		}

		c.JSON(httpStatus, gin.H{
			"status":   status,
			"database": dbStatus,
			"storage":  storageStatus,
		})
	})

	// ── Auth ──────────────────────────────────────────────────────────────────
	authRL := RateLimitMiddleware(1, 5) // 1 req/s sustained, burst 5
	auth := api.Group("/auth")
	{
		auth.POST("/login", authRL, LoginHandler)
		auth.POST("/refresh", authRL, RefreshHandler)
		auth.POST("/register", RegisterHandler) // always returns 403
		auth.GET("/me", AuthRequired(userRepo), MeHandler)
		auth.POST("/logout", AuthRequired(userRepo), LogoutHandler)
		auth.PATCH("/change-password", AuthRequired(userRepo), ChangePasswordHandler)
	}

	// ── Protected test routes ─────────────────────────────────────────────────
	protected := api.Group("/protected", AuthRequired(userRepo))
	{
		protected.GET("/me", ProtectedMeHandler)
		protected.GET("/director-engineer", RequireRoles("direktor", "inzenjer"), ProtectedDirectorEngineerHandler)
		protected.GET("/admin", RequireRoles("direktor", "inzenjer", "administracija"), ProtectedAdminHandler)
		protected.GET("/poslovoda", RequireRoles("direktor", "inzenjer", "poslovoda"), ProtectedPoslovodaHandler)
	}

	// ── Business modules ──────────────────────────────────────────────────────
	routes.RegisterEmployeeRoutes(api, empHandler, AuthRequired(userRepo), RequireRoles)
	projectsGroup := routes.RegisterProjectRoutes(api, projHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterProjectMaterialRoutes(projectsGroup, matHandler, RequireRoles)
	routes.RegisterDailyReportRoutes(api, drHandler, attachHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterReportsRoutes(api, reportsHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterMaterialPurchasesRoutes(api, mpHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterInventoryRoutes(api, invHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterWorkerHoursRoutes(api, whHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterManagementHoursRoutes(api, mhHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterScheduleRoutes(api, scheduleHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterCompanyAssetsRoutes(api, caHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterDocumentationRoutes(api, empDocHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterFinanceRoutes(api, financeHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterAnalyticsRoutes(api, analyticsHandler, coldOpsHandler, revenueHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterProjectDocumentRoutes(projectsGroup, docHandler, folderHandler, RequireRoles)
	routes.RegisterWarehouseRoutes(api, warehouseHandler, AuthRequired(userRepo), RequireRoles)
	routes.RegisterPermissionRoutes(api, permHandler, AuthRequired(userRepo), RequireRoles)

	// Batch upload is registered on a separate group without the standard 10 MB body limit.
	// It applies its own 512 MB limit and requires the same auth/role middleware.
	batchGroup := router.Group("/api/projects",
		BodySizeLimitMiddleware(Config.MaxBatchUploadSizeMB<<20),
		AuthRequired(userRepo),
		RequireRoles("direktor", "inzenjer"),
	)
	batchGroup.POST("/:id/documents/folder-upload", folderHandler.BatchUpload)

	// ── Debug (development only) ──────────────────────────────────────────────
	if Config.Env == "development" {
		debug := api.Group("/debug")
		debug.GET("/db-summary", GetDBSummary)
		debug.GET("/reports", ReportsDebug)
	}

	// ── HTTP server with graceful shutdown ────────────────────────────────────
	srv := &http.Server{
		Addr:    ":" + Config.ServerPort,
		Handler: router,
	}

	go func() {
		slog.Info("starting server", "port", Config.ServerPort, "env", Config.Env, "version", Config.AppVersion)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("server forced to shutdown: %v", err)
	}
	slog.Info("server stopped")
}
