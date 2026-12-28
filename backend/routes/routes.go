package routes

import (
	"backend/internal/communication"
	"backend/internal/identity"
	"backend/internal/placement"
	"backend/internal/reporting"
	"backend/middleware"
	"context"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"
)

func SetupRoutes(router *gin.Engine, db *mongo.Database) {

	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "message": "Server is running"})
	})
	router.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.Client().Ping(ctx, nil); err != nil {
			c.JSON(503, gin.H{"status": "not ready"})
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	})

	studentController := identity.NewStudentController(db)
	tpoController := identity.NewTPOController(db)
	authController := identity.NewAuthController(db, studentController, tpoController)
	studentApplications := placement.NewStudentApplicationsHandler(db)
	studentNotifications := communication.NewStudentNotificationHandler(db)
	recruiterNotifications := communication.NewRecruiterNotificationHandler(db)
	recruiterHandler := placement.NewRecruiterHandler(db)
	reports := reporting.NewHandler(db)
	tPOPlacement := placement.NewTPOHandler(db)
	tPOCommunication := communication.NewTPOHandler(db)
	profiles := identity.NewProfileHandler(db)
	jobController := placement.NewJobController(db)
	adminIdentity := identity.NewAdminHandler(db)
	adminPlacement := placement.NewAdminHandler(db)
	adminReporting := reporting.NewAdminHandler(db)
	adminCommunication := communication.NewAdminHandler(db)
	companyController := placement.NewCompanyController(db)

	api := router.Group("/api/v1")
	{
		public := api.Group("/auth")
		{
			public.POST("/login", identity.NewLoginHandler(db, os.Getenv("JWT_SECRET")))
		}
		studentRoutes := api.Group("/student")
		studentRoutes.Use(middleware.AuthMiddleware("student"), middleware.CurrentAccount(db.Collection("users")))
		{
			studentRoutes.GET("/jobs", jobController.GetAvailableJobs)
			studentRoutes.GET("/jobs/:jobId", jobController.GetJobById)
			studentRoutes.GET("/applications", studentApplications.GetMyApplications)
			studentRoutes.GET("/applications/:applicationId", studentApplications.GetApplicationDetails)
			studentRoutes.POST("/jobs/:jobId/apply", jobController.ApplyForJob)
			studentRoutes.GET("/notifications", studentNotifications.GetMyNotifications)
		}
		tpoRoutes := api.Group("/tpo")
		tpoRoutes.Use(middleware.AuthMiddleware("tpo"), middleware.CurrentAccount(db.Collection("users")))
		{
			tpoRoutes.GET("/analytics", reports.GetTPOAnalyticsDashboard)
			tpoRoutes.GET("/companies", companyController.GetAllCompanies)
			tpoRoutes.POST("/drives", tPOPlacement.CreateDrive)
			tpoRoutes.POST("/reports", reports.GenerateReport)
			tpoRoutes.GET("/drives", tPOPlacement.GetAllDrives)
			tpoRoutes.GET("/drives/:driveId", tPOPlacement.GetDriveDetails)
			tpoRoutes.GET("/drives/:driveId/applications", tPOPlacement.GetDriveApplications)
			tpoRoutes.PUT("/drives/:driveId/status", tPOPlacement.UpdateDriveStatus)
			tpoRoutes.GET("/analytics/company-placements", reports.GetCompanyWisePlacements)
			tpoRoutes.GET("/analytics/salary", reports.GetSalaryAnalytics)
			tpoRoutes.GET("/analytics/trends", reports.GetPlacementTrends)
			tpoRoutes.GET("/reports/export", reports.ExportReport)
			tpoRoutes.GET("/reports/download/:file", reports.DownloadReport)
			tpoRoutes.POST("/notifications", tPOCommunication.SendNotification)
			tpoRoutes.POST("/notifications/preview", tPOCommunication.PreviewNotification)
			tpoRoutes.GET("/notifications", tPOCommunication.GetNotificationHistory)
			tpoRoutes.GET("/students/search", profiles.SearchStudents)
			tpoRoutes.GET("/students", tpoController.GetStudentsInDepartment)
		}

		recruiterRoutes := api.Group("/rec")
		recruiterRoutes.Use(middleware.AuthMiddleware("rec"), middleware.CurrentAccount(db.Collection("users")))
		{
			recruiterRoutes.GET("/candidates", recruiterHandler.GetRecruiterCandidates)
			recruiterRoutes.GET("/resumes/download-all", recruiterHandler.DownloadAllResumes)
			recruiterRoutes.GET("/resumes/download.zip", recruiterHandler.DownloadResumesArchive)
			recruiterRoutes.GET("/job-drives", recruiterHandler.GetCompanyJobDrives)
			recruiterRoutes.GET("/job-drives/:jobId", recruiterHandler.GetJobDriveDetails)
			recruiterRoutes.GET("/job-drives/:jobId/students/:studentId", recruiterHandler.GetStudentDetailsForJobDrive)
			recruiterRoutes.PUT("/job-drives/:jobId/students/status", recruiterHandler.UpdateStudentApplicationStatus)
			recruiterRoutes.GET("/notifications", recruiterNotifications.GetRecruiterNotifications)
			recruiterRoutes.GET("/stats", reports.GetRecStats)
		}
		protected := api.Group("/")
		protected.Use(middleware.AuthMiddleware("student", "tpo", "admin", "rec"), middleware.MatchRoleParameter(), middleware.CurrentAccount(db.Collection("users")))
		{
			protected.GET("/profile/:role", authController.GetProfileByRole)
			protected.GET("/dashboard/:role", reports.GetDashboardByRole)
			protected.PUT("/profile/:role", profiles.UpdateSkills)
		}

		adminRoutes := api.Group("/admin")
		adminRoutes.Use(middleware.AuthMiddleware("admin"), middleware.CurrentAccount(db.Collection("users")))
		{
			adminRoutes.GET("/students", adminIdentity.GetStudents)
			adminRoutes.POST("/student", adminIdentity.AddStudent)
			adminRoutes.PATCH("/users/:userId", adminIdentity.UpdateUser)
			adminRoutes.POST("/students/upload-csv", adminIdentity.AddStudentsBatch)
			adminRoutes.GET("/tpos", adminIdentity.GetAllTPOs)
			adminRoutes.POST("/tpo", adminIdentity.AddTPO)
			adminRoutes.GET("/companies", companyController.GetAllCompanies)
			adminRoutes.POST("/company", companyController.AddCompanyWithRecruiters)
			adminRoutes.POST("/company/:id/recruiter", companyController.AddRecruiterToCompany)
			adminRoutes.PATCH("/companies/:companyId", adminPlacement.UpdateCompany)
			adminRoutes.POST("/announcements", adminCommunication.SendAnnouncement)
			adminRoutes.GET("/analytics/placements", adminReporting.GetPlacementStats)
			adminRoutes.GET("/analytics/companies", adminReporting.GetCompanyAnalytics)
			adminRoutes.POST("/drives", adminPlacement.CreateJobDrive)
			adminRoutes.GET("/drives", adminPlacement.GetAllDrives)
			adminRoutes.GET("/drives/:driveId", adminPlacement.GetDriveDetails)
			adminRoutes.GET("/drives/:driveId/applications", adminPlacement.GetDriveApplications)
			adminRoutes.PUT("/drives/:driveId/status", adminPlacement.UpdateDriveStatus)
			adminRoutes.PATCH("/drives/:driveId", adminPlacement.UpdateDrive)
			adminRoutes.PATCH("/applications/:applicationId", adminPlacement.UpdateApplication)
			adminRoutes.GET("/reports/export", adminReporting.ExportReport)
		}

	}
}
