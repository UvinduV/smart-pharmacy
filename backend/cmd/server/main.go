package main

import (
	"context"
	"log"
	_ "time/tzdata" // time zone names (like Asia/Colombo) must work even on a minimal Docker image

	"github.com/gin-gonic/gin"

	"pharmacy/internal/config"
	"pharmacy/internal/database"
	"pharmacy/internal/handler"
	"pharmacy/internal/middleware"
	"pharmacy/internal/models"
	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	client, err := database.Connect(context.Background(), cfg.MongoURI)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer client.Disconnect(context.Background())
	log.Println("connected to MongoDB")

	// GIN_MODE comes from .env; Gin reads it from the environment.
	r := gin.New()
	r.Use(gin.Logger(), handler.Recovery(), middleware.CORS(cfg.FrontendURL))

	if err := r.SetTrustedProxies(nil); err != nil {
		log.Fatalf("trusted proxies: %v", err)
	}
	r.NoRoute(handler.NoRoute)
	r.NoMethod(handler.NoMethod)
	r.HandleMethodNotAllowed = true

	db := client.Database(cfg.MongoDB)
	userRepo := repository.NewUserRepository(db)
	authService := service.NewAuthService(userRepo, cfg.JWTSecret, cfg.JWTTTL)
	authHandler := handler.NewAuthHandler(authService)
	userHandler := handler.NewUserHandler(service.NewUserService(userRepo))
	supplierRepo := repository.NewSupplierRepository(db)
	supplierHandler := handler.NewSupplierHandler(service.NewSupplierService(supplierRepo))
	drugRepo := repository.NewDrugRepository(db)
	patientRepo := repository.NewPatientRepository(db)
	orderHandler := handler.NewPurchaseOrderHandler(service.NewPurchaseOrderService(
		repository.NewPurchaseOrderRepository(db), supplierRepo, drugRepo))
	drugHandler := handler.NewDrugHandler(service.NewDrugService(drugRepo))
	saleHandler := handler.NewSaleHandler(service.NewSaleService(repository.NewSaleRepository(db), drugRepo, userRepo))
	patientHandler := handler.NewPatientHandler(service.NewPatientService(patientRepo))
	rxHandler := handler.NewPrescriptionHandler(service.NewPrescriptionService(
		repository.NewPrescriptionRepository(db), patientRepo, drugRepo, userRepo, service.NoInteractionChecker{}))
	stockHandler := handler.NewStockHandler(service.NewStockService(repository.NewStockRepository(db)))
	alertRepo := repository.NewAlertRepository(db)
	alertHandler := handler.NewAlertHandler(service.NewAlertService(alertRepo))
	reportHandler := handler.NewReportHandler(service.NewReportService(
		repository.NewReportRepository(db), repository.NewStockRepository(db), alertRepo))
	dashboardHandler := handler.NewDashboardHandler(service.NewDashboardService(
		service.NewReportService(repository.NewReportRepository(db), repository.NewStockRepository(db), alertRepo),
		service.NewAlertService(alertRepo)))
	batchHandler := handler.NewBatchHandler(service.NewBatchService(repository.NewBatchRepository(db), drugRepo))

	r.GET("/health", handler.NewHealthHandler(client).Check)

	r.POST("/auth/login", authHandler.Login)
	r.GET("/auth/me", middleware.Authenticate(authService), authHandler.Me)

	// Users: admin only.
	users := r.Group("/users", middleware.Authenticate(authService), middleware.RequireRole(models.RoleAdmin))
	users.POST("", userHandler.Create)
	users.GET("", userHandler.List)
	users.GET("/:id", userHandler.Get)
	users.PUT("/:id", userHandler.Update)
	users.PATCH("/:id/status", userHandler.SetStatus)

	// Drugs: every role can view, admin and pharmacist can change.
	adminOrPharmacist := middleware.RequireRole(models.RoleAdmin, models.RolePharmacist)
	drugs := r.Group("/drugs", middleware.Authenticate(authService))
	drugs.GET("", drugHandler.List)
	drugs.GET("/:id", drugHandler.Get)
	drugs.POST("", adminOrPharmacist, drugHandler.Create)
	drugs.PUT("/:id", adminOrPharmacist, drugHandler.Update)
	drugs.PATCH("/:id/status", adminOrPharmacist, drugHandler.SetStatus)
	drugs.GET("/:id/batches", batchHandler.ListByDrug)

	// Batches: every role can view, admin and pharmacist can add.
	batches := r.Group("/batches", middleware.Authenticate(authService))
	batches.GET("/:id", batchHandler.Get)
	batches.POST("", adminOrPharmacist, batchHandler.Create)

	// Stock: every role can see stock levels (the POS needs them); the low-stock list is for admin and pharmacist.
	stock := r.Group("/stock", middleware.Authenticate(authService))
	stock.GET("", stockHandler.List)
	stock.GET("/low", adminOrPharmacist, stockHandler.Low)

	// Expiry alerts: admin and pharmacist only.
	alerts := r.Group("/alerts", middleware.Authenticate(authService), adminOrPharmacist)
	alerts.GET("/expiry", alertHandler.Expiring)
	alerts.GET("/expired", alertHandler.Expired)

	// Reports: admin sees all of them; the pharmacist ("limited") sees only the stock reports, not sales or revenue.
	reports := r.Group("/reports", middleware.Authenticate(authService))
	reports.GET("/sales/daily", middleware.RequireRole(models.RoleAdmin), reportHandler.DailySales)
	reports.GET("/low-stock", adminOrPharmacist, reportHandler.LowStock)
	reports.GET("/expired", adminOrPharmacist, reportHandler.Expired)

	// Owner dashboard: shows revenue, so admin only.
	r.GET("/dashboard", middleware.Authenticate(authService), middleware.RequireRole(models.RoleAdmin), dashboardHandler.Get)

	// Suppliers: admin and pharmacist only.
	suppliers := r.Group("/suppliers", middleware.Authenticate(authService), adminOrPharmacist)
	suppliers.POST("", supplierHandler.Create)
	suppliers.GET("", supplierHandler.List)
	suppliers.GET("/:id", supplierHandler.Get)
	suppliers.PUT("/:id", supplierHandler.Update)

	// Sales: pharmacist and cashier make sales; admin can only view. A cashier sees only their own sales.
	sales := r.Group("/sales", middleware.Authenticate(authService))
	sales.POST("", middleware.RequireRole(models.RolePharmacist, models.RoleCashier), saleHandler.Create)
	sales.GET("", saleHandler.List)
	sales.GET("/:id", saleHandler.Get)

	// Prescriptions: admin can view, pharmacist can create and cancel. Cashiers have no access.
	rx := r.Group("/prescriptions", middleware.Authenticate(authService), adminOrPharmacist)
	rx.GET("", rxHandler.List)
	rx.GET("/:id", rxHandler.Get)
	rx.POST("", middleware.RequireRole(models.RolePharmacist), rxHandler.Create)
	rx.POST("/:id/cancel", middleware.RequireRole(models.RolePharmacist), rxHandler.Cancel)

	// Patients: admin can view, pharmacist can also register and edit. Cashiers have no access.
	patients := r.Group("/patients", middleware.Authenticate(authService), adminOrPharmacist)
	patients.GET("", patientHandler.List)
	patients.GET("/:id", patientHandler.Get)
	patients.POST("", middleware.RequireRole(models.RolePharmacist), patientHandler.Create)
	patients.PUT("/:id", middleware.RequireRole(models.RolePharmacist), patientHandler.Update)

	// Purchase orders: admin and pharmacist only.
	orders := r.Group("/purchase-orders", middleware.Authenticate(authService), adminOrPharmacist)
	orders.POST("", orderHandler.Create)
	orders.GET("", orderHandler.List)
	orders.GET("/:id", orderHandler.Get)
	orders.POST("/:id/receive", orderHandler.Receive)

	log.Printf("API listening on :%s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server: %v", err)
	}
}
