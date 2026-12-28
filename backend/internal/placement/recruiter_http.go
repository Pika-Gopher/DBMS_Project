package placement

import (
	"backend/internal/communication"
	"backend/models"
	"context"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"net/http"
	"os"
	"strings"
	"time"
)

type RecruiterHandler struct{ UserCollection, JobCollection, ApplicationCollection, ResumeCollection, CompanyCollection *mongo.Collection }

func NewRecruiterHandler(db *mongo.Database) *RecruiterHandler {
	return &RecruiterHandler{UserCollection: db.Collection("users"), JobCollection: db.Collection("jobs"), ApplicationCollection: db.Collection("applications"), ResumeCollection: db.Collection("resumes"), CompanyCollection: db.Collection("companies")}
}

func (dc *RecruiterHandler) DownloadAllResumes(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	recruiterID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid recruiter ID"})
		return
	}

	var recruiter models.User
	err = dc.UserCollection.FindOne(ctx, bson.M{"_id": recruiterID}).Decode(&recruiter)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recruiter not found"})
		return
	}

	if recruiter.CompanyID == nil {
		c.JSON(http.StatusOK, gin.H{
			"message":        "No company associated. Cannot generate resume zip file.",
			"downloadUrl":    "",
			"fileSize":       "0 MB",
			"candidateCount": 0,
			"note":           "Please contact admin to associate your account with a company.",
		})
		return
	}

	entries, err := ShortlistedResumes(ctx, dc.UserCollection.Database(), *recruiter.CompanyID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to prepare resume download"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "Resume archive ready for download", "downloadUrl": "/api/v1/rec/resumes/download.zip",
		"fileSize": "", "candidateCount": len(entries), "expiresAt": nil,
	})
}

func (dc *RecruiterHandler) DownloadResumesArchive(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
	defer cancel()
	userID, _ := c.Get("userID")
	id, err := primitive.ObjectIDFromHex(userID.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid recruiter ID"})
		return
	}
	var recruiter models.User
	if err := dc.UserCollection.FindOne(ctx, bson.M{"_id": id, "role": "rec"}).Decode(&recruiter); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recruiter not found"})
		return
	}
	if recruiter.CompanyID == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "Recruiter has no associated company"})
		return
	}
	entries, err := ShortlistedResumes(ctx, dc.UserCollection.Database(), *recruiter.CompanyID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to prepare resume download"})
		return
	}
	archive, err := ResumeArchive(ctx, entries, nil)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Could not download one or more resumes"})
		return
	}
	c.Header("Content-Disposition", `attachment; filename="shortlisted-resumes.zip"`)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/zip", archive)
}

func (dc *RecruiterHandler) GetCompanyJobDrives(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	recruiterID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid recruiter ID"})
		return
	}

	var recruiter models.User
	err = dc.UserCollection.FindOne(ctx, bson.M{"_id": recruiterID}).Decode(&recruiter)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recruiter not found"})
		return
	}

	if recruiter.CompanyID == nil {
		c.JSON(http.StatusOK, gin.H{
			"jobDrives": []gin.H{},
			"total":     0,
			"message":   "No company associated. Please contact admin to associate your account with a company.",
		})
		return
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{"company_name.companyId": *recruiter.CompanyID},
		},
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
				"totalApplications": bson.M{"$size": "$applications"},
				"shortlistedCount": bson.M{
					"$size": bson.M{
						"$filter": bson.M{
							"input": "$applications",
							"cond":  bson.M{"$eq": []interface{}{"$$this.status", "shortlisted"}},
						},
					},
				},
				"selectedCount": bson.M{
					"$size": bson.M{
						"$filter": bson.M{
							"input": "$applications",
							"cond":  bson.M{"$eq": []interface{}{"$$this.status", "selected"}},
						},
					},
				},
			},
		},
		{
			"$sort": bson.M{"created_at": -1},
		},
	}

	cursor, err := dc.JobCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch company job drives"})
		return
	}

	var jobDrives []bson.M
	if err = cursor.All(ctx, &jobDrives); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode job drives"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"jobDrives": jobDrives,
		"total":     len(jobDrives),
	})
}

func (dc *RecruiterHandler) GetJobDriveDetails(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	recruiterID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid recruiter ID"})
		return
	}

	jobDriveID := c.Param("jobId")
	jobDriveObjectID, err := primitive.ObjectIDFromHex(jobDriveID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid job drive ID"})
		return
	}

	var recruiter models.User
	err = dc.UserCollection.FindOne(ctx, bson.M{"_id": recruiterID}).Decode(&recruiter)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recruiter not found"})
		return
	}

	if recruiter.CompanyID == nil {
		c.JSON(http.StatusOK, gin.H{
			"jobDrive":   nil,
			"candidates": []gin.H{},
			"message":    "No company associated. Please contact admin.",
		})
		return
	}

	var jobDrive models.Job
	err = dc.JobCollection.FindOne(ctx, bson.M{
		"_id":                    jobDriveObjectID,
		"company_name.companyId": *recruiter.CompanyID,
	}).Decode(&jobDrive)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job drive not found or not accessible"})
		return
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{"job_id": jobDriveObjectID},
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
					"_id":             "$student._id",
					"firstName":       "$student.firstName",
					"lastName":        "$student.lastName",
					"email":           "$student.email",
					"rollNumber":      "$student.rollNumber",
					"department":      "$student.department",
					"cgpa":            "$student.cgpa",
					"skills":          "$student.skills",
					"placementStatus": "$student.placedStatus",
					"gender":          "$student.gender",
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch job drive applications"})
		return
	}

	var applications []bson.M
	if err = cursor.All(ctx, &applications); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode applications"})
		return
	}

	totalApplications := len(applications)
	statusCounts := map[string]int{
		"applied":     0,
		"shortlisted": 0,
		"rejected":    0,
		"selected":    0,
		"interviewed": 0,
	}

	for _, app := range applications {
		if status, ok := app["status"].(string); ok {
			statusCounts[status]++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"jobDrive": gin.H{
			"_id":                  jobDrive.ID,
			"position":             jobDrive.Position,
			"company":              jobDrive.CompanyName,
			"description":          jobDrive.Description,
			"salary_range":         jobDrive.SalaryRange,
			"location":             jobDrive.Location,
			"application_deadline": jobDrive.ApplicationDeadline,
			"status":               jobDrive.Status,
			"created_at":           jobDrive.CreatedAt,
			"eligibility":          jobDrive.Eligibility,
		},
		"statistics": gin.H{
			"totalApplications": totalApplications,
			"applied":           statusCounts["applied"],
			"shortlisted":       statusCounts["shortlisted"],
			"rejected":          statusCounts["rejected"],
			"selected":          statusCounts["selected"],
			"interviewed":       statusCounts["interviewed"],
		},
		"candidates": applications,
	})
}

func (dc *RecruiterHandler) GetRecruiterCandidates(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	recruiterID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid recruiter ID"})
		return
	}

	var recruiter models.User
	err = dc.UserCollection.FindOne(ctx, bson.M{"_id": recruiterID}).Decode(&recruiter)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recruiter not found"})
		return
	}

	if recruiter.CompanyID == nil {
		c.JSON(http.StatusOK, gin.H{
			"candidates":       []gin.H{},
			"total":            0,
			"message":          "No company associated. Please contact admin to associate your account with a company.",
			"jobPosition":      "",
			"totalShortlisted": 0,
		})
		return
	}

	jobCursor, err := dc.JobCollection.Find(ctx, bson.M{"company_name.companyId": *recruiter.CompanyID})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch company jobs"})
		return
	}

	var jobs []models.Job
	if err = jobCursor.All(ctx, &jobs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode jobs"})
		return
	}

	var jobIDs []primitive.ObjectID
	for _, job := range jobs {
		jobIDs = append(jobIDs, job.ID)
	}

	if len(jobIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"candidates": []gin.H{},
			"total":      0,
			"message":    "No candidates found for your company",
		})
		return
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{
				"job_id": bson.M{"$in": jobIDs},
				"status": "shortlisted",
			},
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
				"from":         "jobs",
				"localField":   "job_id",
				"foreignField": "_id",
				"as":           "job",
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
			"$unwind": "$job",
		},
		{
			"$unwind": bson.M{
				"path":                       "$resume",
				"preserveNullAndEmptyArrays": true,
			},
		},
		{
			"$project": bson.M{
				"_id": 1,
				"student": bson.M{
					"name":       bson.M{"$concat": []interface{}{"$student.firstName", " ", "$student.lastName"}},
					"email":      "$student.email",
					"department": "$student.department",
					"cgpa":       "$student.cgpa",
					"skills":     "$student.skills",
				},
				"job": bson.M{
					"position": "$job.position",
					"title":    "$job.position",
				},
				"resume": bson.M{
					"file_url": "$resume.file_url",
				},
				"appliedOn": "$applied_on",
			},
		},
		{
			"$sort": bson.M{"appliedOn": -1},
		},
	}

	cursor, err := dc.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch candidates"})
		return
	}

	var candidates []bson.M
	if err = cursor.All(ctx, &candidates); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode candidates"})
		return
	}

	actualCandidates := make([]gin.H, 0, len(candidates))
	for _, candidate := range candidates {
		student, _ := candidate["student"].(bson.M)
		resume, _ := candidate["resume"].(bson.M)
		var skills []string
		if values, ok := student["skills"].(primitive.A); ok {
			for _, value := range values {
				if skill, ok := value.(string); ok {
					skills = append(skills, skill)
				}
			}
		}
		actualCandidates = append(actualCandidates, gin.H{
			"studentName": student["name"], "department": student["department"], "gpa": student["cgpa"],
			"keySkills": strings.Join(skills, ", "), "resumeUrl": resume["file_url"],
		})
	}
	jobPosition := ""
	if len(jobs) == 1 {
		jobPosition = jobs[0].Position
	}

	c.JSON(http.StatusOK, gin.H{
		"candidates":       actualCandidates,
		"actualData":       candidates,
		"total":            len(actualCandidates),
		"jobPosition":      jobPosition,
		"totalShortlisted": len(actualCandidates),
	})
}

func (dc *RecruiterHandler) GetStudentDetailsForJobDrive(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	recruiterID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid recruiter ID"})
		return
	}

	jobDriveID := c.Param("jobId")
	studentID := c.Param("studentId")

	jobDriveObjectID, err := primitive.ObjectIDFromHex(jobDriveID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid job drive ID"})
		return
	}

	studentObjectID, err := primitive.ObjectIDFromHex(studentID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid student ID"})
		return
	}

	var recruiter models.User
	err = dc.UserCollection.FindOne(ctx, bson.M{"_id": recruiterID}).Decode(&recruiter)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recruiter not found"})
		return
	}

	if recruiter.CompanyID == nil {
		c.JSON(http.StatusOK, gin.H{
			"student": nil,
			"message": "No company associated. Please contact admin.",
		})
		return
	}

	var jobDrive models.Job
	err = dc.JobCollection.FindOne(ctx, bson.M{
		"_id":                    jobDriveObjectID,
		"company_name.companyId": *recruiter.CompanyID,
	}).Decode(&jobDrive)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job drive not found or not accessible"})
		return
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{
				"job_id":     jobDriveObjectID,
				"student_id": studentObjectID,
			},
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
				"application": bson.M{
					"_id":        "$_id",
					"status":     "$status",
					"applied_on": "$applied_on",
					"remarks":    "$remarks",
				},
				"student": bson.M{
					"_id":             "$student._id",
					"firstName":       "$student.firstName",
					"lastName":        "$student.lastName",
					"email":           "$student.email",
					"rollNumber":      "$student.rollNumber",
					"department":      "$student.department",
					"cgpa":            "$student.cgpa",
					"skills":          "$student.skills",
					"placementStatus": "$student.placedStatus",
					"gender":          "$student.gender",
					"createdAt":       "$student.createdAt",
				},
				"resume": bson.M{
					"_id":        "$resume._id",
					"file_url":   "$resume.file_url",
					"parsedData": "$resume.parsedData",
				},
			},
		},
	}

	cursor, err := dc.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch student details"})
		return
	}

	var results []bson.M
	if err = cursor.All(ctx, &results); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode student details"})
		return
	}

	if len(results) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Student application not found for this job drive"})
		return
	}

	studentData := results[0]

	c.JSON(http.StatusOK, gin.H{
		"jobDrive": gin.H{
			"_id":      jobDrive.ID,
			"position": jobDrive.Position,
			"company":  jobDrive.CompanyName,
		},
		"studentDetails": studentData,
	})
}

func (dc *RecruiterHandler) UpdateStudentApplicationStatus(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	recruiterID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid recruiter ID"})
		return
	}

	jobID := c.Param("jobId")
	jobObjectID, err := primitive.ObjectIDFromHex(jobID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid job ID"})
		return
	}

	type StudentStatusUpdate struct {
		StudentID      string `json:"studentId" binding:"required"`
		Status         string `json:"status" binding:"required"`
		Remarks        string `json:"remarks,omitempty"`
		ExpectedStatus string `json:"expectedStatus,omitempty"`
	}

	type BulkStatusUpdateRequest struct {
		Updates      []StudentStatusUpdate `json:"updates" binding:"required"`
		Confirmation string                `json:"confirmation,omitempty"`
		Reason       string                `json:"reason,omitempty"`
	}

	var req BulkStatusUpdateRequest

	bodyBytes, err := c.GetRawData()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to read request body", "details": err.Error()})
		return
	}

	if err := json.Unmarshal(bodyBytes, &req); err != nil {

		var compact []struct {
			ID      string `json:"id"`
			Status  string `json:"status"`
			Remarks string `json:"remarks,omitempty"`
		}
		if err2 := json.Unmarshal(bodyBytes, &compact); err2 != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format", "details": err.Error()})
			return
		}

		for _, v := range compact {

			normalized := strings.ToLower(v.Status)
			req.Updates = append(req.Updates, StudentStatusUpdate{StudentID: v.ID, Status: normalized, Remarks: v.Remarks})
		}
	} else {

		for i := range req.Updates {
			req.Updates[i].Status = strings.ToLower(req.Updates[i].Status)
		}
	}

	if len(req.Updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "At least one student update is required"})
		return
	}

	validStatuses := []string{"applied", "shortlisted", "selected", "rejected", "interviewed"}
	for _, update := range req.Updates {
		isValidStatus := false
		for _, status := range validStatuses {
			if update.Status == status {
				isValidStatus = true
				break
			}
		}
		if !isValidStatus {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":         "Invalid application status: " + update.Status,
				"validStatuses": validStatuses,
			})
			return
		}
	}

	var recruiter models.User
	err = dc.UserCollection.FindOne(ctx, bson.M{"_id": recruiterID}).Decode(&recruiter)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recruiter not found"})
		return
	}

	if recruiter.CompanyID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No company associated. Cannot update application status."})
		return
	}

	var job models.Job
	err = dc.JobCollection.FindOne(ctx, bson.M{
		"_id":                    jobObjectID,
		"company_name.companyId": *recruiter.CompanyID,
	}).Decode(&job)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found or not accessible"})
		return
	}

	successCount := 0
	failedCount := 0
	var updateResults []gin.H

	statusGroups := make(map[string][]primitive.ObjectID)

	for _, update := range req.Updates {
		studentObjectID, err := primitive.ObjectIDFromHex(update.StudentID)
		if err != nil {
			failedCount++
			updateResults = append(updateResults, gin.H{
				"studentId": update.StudentID,
				"status":    "failed",
				"error":     "Invalid student ID",
			})
			continue
		}

		filter := bson.M{
			"job_id":     jobObjectID,
			"student_id": studentObjectID,
		}
		var current struct {
			ID     primitive.ObjectID `bson:"_id"`
			Status string             `bson:"status"`
		}
		if err := dc.ApplicationCollection.FindOne(ctx, filter).Decode(&current); err != nil {
			failedCount++
			updateResults = append(updateResults, gin.H{"studentId": update.StudentID, "status": "failed", "error": "Application not found or update failed"})
			continue
		}
		finalCorrection := (current.Status == "selected" || current.Status == "rejected") && current.Status != update.Status
		confirmed := req.Confirmation == "CONFIRM" && strings.TrimSpace(req.Reason) != "" && update.ExpectedStatus == current.Status
		if finalCorrection && strings.EqualFold(os.Getenv("STATUS_CORRECTION_ENFORCED"), "true") && !confirmed {
			failedCount++
			updateResults = append(updateResults, gin.H{"studentId": update.StudentID, "status": "failed", "error": "Confirmation, reason and current status are required; update your app or refresh and try again"})
			continue
		}
		if update.ExpectedStatus != "" && update.ExpectedStatus != current.Status {
			failedCount++
			updateResults = append(updateResults, gin.H{"studentId": update.StudentID, "status": "failed", "error": "Application status changed; refresh and try again"})
			continue
		}
		if current.Status == update.Status {
			result, err := dc.ApplicationCollection.UpdateOne(ctx, bson.M{"_id": current.ID, "status": current.Status}, bson.M{"$set": bson.M{"status": current.Status}})
			if err != nil || result.MatchedCount == 0 {
				failedCount++
				updateResults = append(updateResults, gin.H{"studentId": update.StudentID, "status": "failed", "error": "Application status changed; refresh and try again"})
				continue
			}
			successCount++
			updateResults = append(updateResults, gin.H{"studentId": update.StudentID, "status": "success", "newStatus": update.Status})
			continue
		}
		filter["_id"] = current.ID
		filter["status"] = current.Status

		updateDoc := bson.M{
			"$set": bson.M{
				"status":     update.Status,
				"updated_on": time.Now(),
			},
		}
		if finalCorrection && confirmed {
			updateDoc["$push"] = bson.M{"statusCorrections": bson.M{
				"from": current.Status, "to": update.Status, "reason": strings.TrimSpace(req.Reason),
				"actorId": recruiterID, "at": time.Now(),
			}}
		}

		result, err := dc.ApplicationCollection.UpdateOne(ctx, filter, updateDoc)
		if err != nil || result.MatchedCount == 0 {
			failedCount++
			updateResults = append(updateResults, gin.H{
				"studentId": update.StudentID,
				"status":    "failed",
				"error":     "Application not found or update failed",
			})
			continue
		}

		successCount++
		updateResults = append(updateResults, gin.H{
			"studentId": update.StudentID,
			"status":    "success",
			"newStatus": update.Status,
		})

		if statusGroups[update.Status] == nil {
			statusGroups[update.Status] = []primitive.ObjectID{}
		}
		statusGroups[update.Status] = append(statusGroups[update.Status], studentObjectID)
	}

	notificationsSent := 0
	companyName := job.CompanyName.Name
	position := job.Position

	for status, studentIDs := range statusGroups {
		var notification models.Notification

		switch status {
		case "shortlisted":
			notification = models.Notification{
				ID:        primitive.NewObjectID(),
				Subject:   "Congratulations! You've been shortlisted",
				Message:   fmt.Sprintf("Great news! Your application for the position of %s at %s has been shortlisted. You will be contacted soon for the next round of the selection process. Please keep your phone and email accessible.", position, companyName),
				IsRead:    false,
				CreatedAt: time.Now(),
			}
		case "selected":
			notification = models.Notification{
				ID:        primitive.NewObjectID(),
				Subject:   "ðŸŽ‰ Congratulations! You've been selected",
				Message:   fmt.Sprintf("Congratulations! We are pleased to inform you that you have been selected for the position of %s at %s. Our HR team will contact you shortly with the offer letter and next steps. Well done!", position, companyName),
				IsRead:    false,
				CreatedAt: time.Now(),
			}
		case "rejected":
			notification = models.Notification{
				ID:        primitive.NewObjectID(),
				Subject:   "Application Status Update",
				Message:   fmt.Sprintf("Thank you for your interest in the position of %s at %s. After careful consideration, we regret to inform you that we are unable to proceed with your application at this time. We encourage you to apply for other suitable positions. Best wishes for your career!", position, companyName),
				IsRead:    false,
				CreatedAt: time.Now(),
			}
		case "interviewed":
			notification = models.Notification{
				ID:        primitive.NewObjectID(),
				Subject:   "Interview Scheduled",
				Message:   fmt.Sprintf("Your interview for the position of %s at %s has been scheduled. Please check your email for detailed information about the interview date, time, and venue. Prepare well and good luck!", position, companyName),
				IsRead:    false,
				CreatedAt: time.Now(),
			}
		default:

			continue
		}

		filter := bson.M{
			"_id":  bson.M{"$in": studentIDs},
			"role": "student",
		}

		updateDoc := bson.M{
			"$push": bson.M{
				"notifications": notification,
			},
		}

		if communication.Enabled() {
			cursor, err := dc.UserCollection.Find(ctx, filter, options.Find().SetProjection(bson.M{"_id": 1}))
			if err == nil {
				var recipients []struct {
					ID primitive.ObjectID `bson:"_id"`
				}
				if err = cursor.All(ctx, &recipients); err == nil {
					ids := make([]primitive.ObjectID, 0, len(recipients))
					for _, recipient := range recipients {
						ids = append(ids, recipient.ID)
					}
					count, sendErr := communication.New(dc.UserCollection.Database()).Send(ctx, ids, notification)
					if sendErr == nil {
						notificationsSent += int(count)
					}
				}
			}
		} else {
			result, err := dc.UserCollection.UpdateMany(ctx, filter, updateDoc)
			if err == nil {
				notificationsSent += int(result.ModifiedCount)
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"message":           "Bulk status update completed",
		"totalUpdates":      len(req.Updates),
		"successCount":      successCount,
		"failedCount":       failedCount,
		"notificationsSent": notificationsSent,
		"results":           updateResults,
		"job": gin.H{
			"id":       job.ID,
			"position": job.Position,
			"company":  companyName,
		},
		"updatedBy": gin.H{
			"recruiterId":   recruiter.ID,
			"recruiterName": recruiter.FirstName + " " + recruiter.LastName,
		},
	})
}
