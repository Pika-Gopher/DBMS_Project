package placement

import (
	"backend/internal/identity"
	"backend/models"
	"context"
	"fmt"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"net/http"
	"strings"
	"time"
)

type TPOHandler struct{ UserCollection, ApplicationCollection, JobCollection, ResumeCollection, CompanyCollection *mongo.Collection }

func NewTPOHandler(db *mongo.Database) *TPOHandler {
	return &TPOHandler{UserCollection: db.Collection("users"), ApplicationCollection: db.Collection("applications"), JobCollection: db.Collection("jobs"), ResumeCollection: db.Collection("resumes"), CompanyCollection: db.Collection("companies")}
}
func (dc *TPOHandler) CreateDrive(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	userIDHex, _ := c.Get("userID")
	tpoID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid TPO ID"})
		return
	}

	var job models.Job
	if err := c.ShouldBindJSON(&job); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}
	for _, course := range job.Eligibility.Course {
		if !strings.EqualFold(strings.TrimSpace(course), strings.TrimSpace(department)) {
			c.JSON(http.StatusForbidden, gin.H{"error": "TPOs can create drives only for their own department"})
			return
		}
	}
	job.Eligibility.Course = []string{department}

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
		err = dc.CompanyCollection.FindOne(ctx, bson.M{"_id": job.CompanyName.CompanyID}).Decode(&company)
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
	job.PostedBy = tpoID
	job.CreatedAt = time.Now()
	job.Status = "open"

	_, err = dc.JobCollection.InsertOne(ctx, job)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create drive"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Drive created successfully",
		"driveId": job.ID,
	})
}

func (dc *TPOHandler) GetAllDrives(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	pipeline := []bson.M{
		{"$match": DepartmentDriveFilter(department)},
		{
			"$lookup": bson.M{
				"from": "applications",
				"let":  bson.M{"driveID": "$_id"},
				"pipeline": []bson.M{
					{"$match": bson.M{"$expr": bson.M{"$eq": []interface{}{"$job_id", "$$driveID"}}}},
					{"$lookup": bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "_scope_student"}},
					{"$unwind": "$_scope_student"},
					{"$match": bson.M{"_scope_student.role": "student", "_scope_student.department": department}},
					{"$project": bson.M{"_scope_student": 0}},
				},
				"as": "applications",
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

	cursor, err := dc.JobCollection.Aggregate(ctx, pipeline)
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

func (dc *TPOHandler) GetDriveDetails(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	driveID := c.Param("driveId")
	objectID, err := primitive.ObjectIDFromHex(driveID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid drive ID"})
		return
	}

	var drive models.Job
	driveFilter := DepartmentDriveFilter(department)
	driveFilter["_id"] = objectID
	err = dc.JobCollection.FindOne(ctx, driveFilter).Decode(&drive)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Drive not found"})
		return
	}

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"job_id": objectID}}},
		{{Key: "$lookup", Value: bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "_scope_student"}}},
		{{Key: "$unwind", Value: "$_scope_student"}},
		{{Key: "$match", Value: bson.M{"_scope_student.role": "student", "_scope_student.department": department}}},
		{{Key: "$project", Value: bson.M{"_scope_student": 0}}},
	}
	cursor, err := dc.ApplicationCollection.Aggregate(ctx, pipeline)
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

func (dc *TPOHandler) GetDriveApplications(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	driveID := c.Param("driveId")
	objectID, err := primitive.ObjectIDFromHex(driveID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid drive ID"})
		return
	}
	driveFilter := DepartmentDriveFilter(department)
	driveFilter["_id"] = objectID
	if err := dc.JobCollection.FindOne(ctx, driveFilter, options.FindOne().SetProjection(bson.M{"_id": 1})).Err(); err != nil {
		if err == mongo.ErrNoDocuments {
			c.JSON(http.StatusNotFound, gin.H{"error": "Drive not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch drive"})
		}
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
			"$match": bson.M{"student.role": "student", "student.department": department},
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

	cursor, err := dc.ApplicationCollection.Aggregate(ctx, pipeline)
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

func (dc *TPOHandler) UpdateDriveStatus(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	driveID := c.Param("driveId")
	objectID, err := primitive.ObjectIDFromHex(driveID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid drive ID"})
		return
	}

	type StatusUpdate struct {
		Status string `json:"status" binding:"required"`
	}

	var req StatusUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	if req.Status != "open" && req.Status != "closed" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Status must be 'open' or 'closed'"})
		return
	}

	update := bson.M{
		"$set": bson.M{
			"status": req.Status,
		},
	}

	// A shared or unrestricted drive affects other departments and is managed by admins.
	filter := bson.M{"_id": objectID, "eligibility.course": department, "$expr": bson.M{"$eq": bson.A{bson.M{"$size": bson.M{"$cond": bson.A{bson.M{"$isArray": "$eligibility.course"}, "$eligibility.course", bson.A{}}}}, 1}}}
	result, err := dc.JobCollection.UpdateOne(ctx, filter, update)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update drive status"})
		return
	}

	if result.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Drive not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Drive status updated successfully",
		"status":  req.Status,
	})
}
