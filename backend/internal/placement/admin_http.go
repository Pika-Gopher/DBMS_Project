package placement

import (
	"backend/internal/platform"
	"backend/models"
	"context"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"net/http"
	"strings"
	"time"
)

type AdminHandler struct{ JobCollection, CompanyCollection, ApplicationCollection *mongo.Collection }

func NewAdminHandler(db *mongo.Database) *AdminHandler {
	return &AdminHandler{JobCollection: db.Collection("jobs"), CompanyCollection: db.Collection("companies"), ApplicationCollection: db.Collection("applications")}
}

func (ac *AdminHandler) applyUpdate(c *gin.Context, collection, parameter string, fields bson.M, sideEffect func(mongo.SessionContext, primitive.ObjectID) error) {
	id, err := primitive.ObjectIDFromHex(c.Param(parameter))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid record ID"})
		return
	}
	if len(fields) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No supported changes provided"})
		return
	}
	actorHex, _ := c.Get("userID")
	actor, _ := primitive.ObjectIDFromHex(actorHex.(string))
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	var effect func(mongo.SessionContext) error
	if sideEffect != nil {
		effect = func(tx mongo.SessionContext) error { return sideEffect(tx, id) }
	}
	err = platform.AuditedAdminUpdateWith(ctx, ac.JobCollection.Database(), collection, id, actor, fields, effect)
	if errors.Is(err, platform.ErrAdminTargetNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Record not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update record"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Record updated successfully"})
}

func (ac *AdminHandler) UpdateCompany(c *gin.Context) {
	var req struct {
		Name        *string `json:"name"`
		Website     *string `json:"website"`
		Industry    *string `json:"industry"`
		Description *string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}
	fields := bson.M{}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Name cannot be empty"})
			return
		}
		fields["name"] = *req.Name
	}
	if req.Website != nil {
		fields["website"] = *req.Website
	}
	if req.Industry != nil {
		fields["industry"] = *req.Industry
	}
	if req.Description != nil {
		fields["description"] = *req.Description
	}
	var effect func(mongo.SessionContext, primitive.ObjectID) error
	if req.Name != nil {
		effect = func(tx mongo.SessionContext, id primitive.ObjectID) error {
			_, err := ac.JobCollection.UpdateMany(tx, bson.M{"company_name.companyId": id}, bson.M{"$set": bson.M{"company_name.name": *req.Name}})
			return err
		}
	}
	ac.applyUpdate(c, "companies", "companyId", fields, effect)
}

func (ac *AdminHandler) UpdateDrive(c *gin.Context) {
	var req struct {
		Position    *string    `json:"position"`
		Description *string    `json:"description"`
		Location    *string    `json:"location"`
		SalaryRange *string    `json:"salary_range"`
		Status      *string    `json:"status"`
		Deadline    *time.Time `json:"application_deadline"`
		Eligibility *struct {
			MinCGPA        *float64  `json:"min_cgpa"`
			Course         *[]string `json:"course"`
			Skills         *[]string `json:"skills"`
			Batch          *[]int    `json:"batch"`
			GraduationYear *int      `json:"graduation_year"`
			MaxBacklogs    *int      `json:"max_backlogs"`
		} `json:"eligibility"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}
	fields := bson.M{}
	if req.Position != nil {
		if strings.TrimSpace(*req.Position) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Position cannot be empty"})
			return
		}
		fields["position"] = *req.Position
	}
	if req.Description != nil {
		fields["description"] = *req.Description
	}
	if req.Location != nil {
		fields["location"] = *req.Location
	}
	if req.SalaryRange != nil {
		fields["salary_range"] = *req.SalaryRange
	}
	if req.Status != nil {
		if *req.Status != "open" && *req.Status != "closed" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Status must be 'open' or 'closed'"})
			return
		}
		fields["status"] = *req.Status
	}
	if req.Deadline != nil {
		if !req.Deadline.After(time.Now()) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Deadline must be in the future"})
			return
		}
		fields["application_deadline"] = *req.Deadline
	}
	if req.Eligibility != nil {
		if (req.Eligibility.MinCGPA != nil && (*req.Eligibility.MinCGPA < 0 || *req.Eligibility.MinCGPA > 10)) || (req.Eligibility.MaxBacklogs != nil && *req.Eligibility.MaxBacklogs < 0) || (req.Eligibility.GraduationYear != nil && *req.Eligibility.GraduationYear < 0) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid eligibility"})
			return
		}
		if req.Eligibility.MinCGPA != nil {
			fields["eligibility.min_cgpa"] = *req.Eligibility.MinCGPA
		}
		if req.Eligibility.Course != nil {
			fields["eligibility.course"] = *req.Eligibility.Course
		}
		if req.Eligibility.Skills != nil {
			fields["eligibility.skills"] = *req.Eligibility.Skills
		}
		if req.Eligibility.Batch != nil {
			fields["eligibility.batch"] = *req.Eligibility.Batch
		}
		if req.Eligibility.GraduationYear != nil {
			fields["eligibility.graduation_year"] = *req.Eligibility.GraduationYear
		}
		if req.Eligibility.MaxBacklogs != nil {
			fields["eligibility.max_backlogs"] = *req.Eligibility.MaxBacklogs
		}
	}
	ac.applyUpdate(c, "jobs", "driveId", fields, nil)
}

func (ac *AdminHandler) UpdateApplication(c *gin.Context) {
	var req struct {
		Status  *string `json:"status"`
		Remarks *string `json:"remarks"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}
	fields := bson.M{}
	if req.Status != nil {
		switch *req.Status {
		case "applied", "shortlisted", "interviewed", "selected", "rejected":
			fields["status"] = *req.Status
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid application status"})
			return
		}
	}
	if req.Remarks != nil {
		if len(*req.Remarks) > 2000 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Remarks are too long"})
			return
		}
		fields["remarks"] = *req.Remarks
	}
	if len(fields) > 0 {
		fields["updated_on"] = time.Now().UTC()
	}
	ac.applyUpdate(c, "applications", "applicationId", fields, nil)
}

// UpdateDriveStatus allows administrators to manage shared drives.
func (ac *AdminHandler) UpdateDriveStatus(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	id, err := primitive.ObjectIDFromHex(c.Param("driveId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid drive ID"})
		return
	}
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}
	if req.Status != "open" && req.Status != "closed" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Status must be 'open' or 'closed'"})
		return
	}
	actorHex, _ := c.Get("userID")
	actor, _ := primitive.ObjectIDFromHex(actorHex.(string))
	err = platform.AuditedAdminUpdate(ctx, ac.JobCollection.Database(), "jobs", id, actor, bson.M{"status": req.Status})
	if errors.Is(err, platform.ErrAdminTargetNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Drive not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update drive status"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Drive status updated successfully", "status": req.Status})
}
func (ac *AdminHandler) CreateJobDrive(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	adminID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid Admin ID"})
		return
	}

	var job models.Job
	if err := c.ShouldBindJSON(&job); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	if job.Position == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Position is required"})
		return
	}
	if job.CompanyName.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Company name is required"})
		return
	}
	if job.Description == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Job description is required"})
		return
	}
	if !job.CompanyName.CompanyID.IsZero() {
		var company models.Company
		err = ac.CompanyCollection.FindOne(ctx, bson.M{"_id": job.CompanyName.CompanyID}).Decode(&company)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid company ID - company not found"})
			return
		}
	}

	if job.ApplicationDeadline.Before(time.Now()) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Application deadline must be in the future"})
		return
	}

	if job.Eligibility.MinCGPA < 0 || job.Eligibility.MinCGPA > 10 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Minimum CGPA must be between 0 and 10"})
		return
	}

	if job.Eligibility.GraduationYear != 0 {
		currentYear := time.Now().Year()
		if job.Eligibility.GraduationYear < currentYear || job.Eligibility.GraduationYear > currentYear+10 {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Graduation year must be between %d and %d", currentYear, currentYear+10)})
			return
		}
	}

	if job.Eligibility.MaxBacklogs < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Maximum backlogs cannot be negative"})
		return
	}

	if job.Location == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Job location is required"})
		return
	}

	job.ID = primitive.NewObjectID()
	job.PostedBy = adminID
	job.CreatedAt = time.Now()
	job.Status = "open"

	_, err = ac.JobCollection.InsertOne(ctx, job)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create drive"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Drive created successfully",
		"driveId": job.ID,
	})
}

func (ac *AdminHandler) GetAllDrives(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pipeline := []bson.M{
		{
			"$lookup": bson.M{
				"from":         "applications",
				"localField":   "_id",
				"foreignField": "job_id",
				"as":           "applications",
			},
		},
		{
			"$addFields": bson.M{
				"applicantCount": bson.M{"$size": "$applications"},
			},
		},
		{
			"$sort": bson.M{"created_at": -1},
		},
	}

	cursor, err := ac.JobCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch drives"})
		return
	}

	var drives []bson.M
	if err = cursor.All(ctx, &drives); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode drives"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"drives": drives,
		"total":  len(drives),
	})
}

func (ac *AdminHandler) GetDriveDetails(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	driveID := c.Param("driveId")
	objectID, err := primitive.ObjectIDFromHex(driveID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid drive ID"})
		return
	}

	var drive models.Job
	err = ac.JobCollection.FindOne(ctx, bson.M{"_id": objectID}).Decode(&drive)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Drive not found"})
		return
	}

	cursor, err := ac.ApplicationCollection.Find(ctx, bson.M{"job_id": objectID})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch applications"})
		return
	}

	var applications []models.Application
	if err = cursor.All(ctx, &applications); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode applications"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"drive":        drive,
		"applications": applications,
		"stats": gin.H{
			"totalApplications": len(applications),
			"applied":           len(applications),
		},
	})
}

func (ac *AdminHandler) GetDriveApplications(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	driveID := c.Param("driveId")
	objectID, err := primitive.ObjectIDFromHex(driveID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid drive ID"})
		return
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{"job_id": objectID},
		},
		{
			"$lookup": bson.M{
				"from":         "users",
				"localField":   "student_id",
				"foreignField": "_id",
				"as":           "student",
			},
		},
		{
			"$lookup": bson.M{
				"from":         "resumes",
				"localField":   "resume_id",
				"foreignField": "_id",
				"as":           "resume",
			},
		},
		{
			"$unwind": "$student",
		},
		{
			"$unwind": bson.M{
				"path":                       "$resume",
				"preserveNullAndEmptyArrays": true,
			},
		},
		{
			"$project": bson.M{
				"_id":        1,
				"status":     1,
				"applied_on": 1,
				"remarks":    1,
				"student": bson.M{
					"_id":        "$student._id",
					"firstName":  "$student.firstName",
					"lastName":   "$student.lastName",
					"email":      "$student.email",
					"department": "$student.department",
					"cgpa":       "$student.cgpa",
					"skills":     "$student.skills",
				},
				"resume": bson.M{
					"_id":      "$resume._id",
					"file_url": "$resume.file_url",
				},
			},
		},
		{
			"$sort": bson.M{"applied_on": -1},
		},
	}

	cursor, err := ac.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch applications"})
		return
	}

	var applications []bson.M
	if err = cursor.All(ctx, &applications); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode applications"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"applications": applications,
		"total":        len(applications),
	})
}
