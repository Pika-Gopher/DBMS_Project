package reporting

import (
	"backend/internal/identity"
	"backend/internal/placement"
	"backend/models"
	"context"
	"fmt"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"math"
	"net/http"
	"strings"
	"time"
)

type Handler struct{ UserCollection, ApplicationCollection, JobCollection, ResumeCollection, CompanyCollection *mongo.Collection }

func NewHandler(db *mongo.Database) *Handler {
	return &Handler{UserCollection: db.Collection("users"), ApplicationCollection: db.Collection("applications"), JobCollection: db.Collection("jobs"), ResumeCollection: db.Collection("resumes"), CompanyCollection: db.Collection("companies")}
}

func (dc *Handler) countDepartmentApplications(ctx context.Context, department, status string) (int64, error) {
	match := bson.M{}
	if status != "" {
		match["status"] = status
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$lookup", Value: bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "student"}}},
		{{Key: "$unwind", Value: "$student"}},
		{{Key: "$match", Value: bson.M{"student.role": "student", "student.department": department}}},
		{{Key: "$count", Value: "total"}},
	}
	cursor, err := dc.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)
	var rows []struct {
		Total int64 `bson:"total"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return rows[0].Total, nil
}

func (dc *Handler) DownloadReport(c *gin.Context) {
	name := c.Param("file")
	parts := strings.Split(name, ".")
	if len(parts) != 2 || !Valid(parts[0], parts[1]) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported report type or format"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}
	rows, err := Rows(ctx, dc.UserCollection.Database(), department, parts[0])
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate report"})
		return
	}
	var data []byte
	contentType := "application/pdf"
	if parts[1] == "csv" {
		data, err = CSV(rows)
		contentType = "text/csv; charset=utf-8"
	} else {
		data = PDF("CampusNest "+parts[0]+" report - "+department, rows)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate report"})
		return
	}
	c.Header("Content-Disposition", "attachment; filename=\""+name+"\"")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, contentType, data)
}

func (dc *Handler) ExportReport(c *gin.Context) {
	reportType := c.Query("type")

	if reportType == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Report type is required"})
		return
	}

	format := c.DefaultQuery("format", "pdf")
	if !Valid(reportType, format) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported report type or format"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	if _, ok := identity.TPODepartment(c, ctx, dc.UserCollection); !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Report ready for download", "reportType": reportType, "format": format, "downloadUrl": "/api/v1/tpo/reports/download/" + reportType + "." + format, "generatedAt": time.Now()})
}

func (dc *Handler) GenerateReport(c *gin.Context) {
	type ReportRequest struct {
		ReportType string `json:"reportType" binding:"required"`
		Department string `json:"department,omitempty"`
		StartDate  string `json:"startDate,omitempty"`
		EndDate    string `json:"endDate,omitempty"`
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	var req ReportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}
	if req.Department != "" && req.Department != department {
		c.JSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this department"})
		return
	}
	req.Department = department

	switch req.ReportType {
	case "placement":
		dc.generatePlacementReport(c, ctx, req)
	case "applications":
		dc.generateApplicationReport(c, ctx, req)
	case "companies":
		dc.generateCompanyReport(c, ctx, req)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid report type"})
	}
}

func (dc *Handler) GetCompanyWisePlacements(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{"status": "selected"},
		},
		{"$lookup": bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "_scope_student"}},
		{"$unwind": "$_scope_student"},
		{"$match": bson.M{"_scope_student.role": "student", "_scope_student.department": department}},
		{
			"$lookup": bson.M{
				"from":         "jobs",
				"localField":   "job_id",
				"foreignField": "_id",
				"as":           "job",
			},
		},
		{
			"$unwind": "$job",
		},
		{
			"$group": bson.M{
				"_id":            "$job.company_name.name",
				"placementCount": bson.M{"$sum": 1},
				"positions":      bson.M{"$addToSet": "$job.position"},
				"salaryRanges":   bson.M{"$addToSet": "$job.salary_range"},
			},
		},
		{
			"$sort": bson.M{"placementCount": -1},
		},
	}

	cursor, err := dc.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch company-wise placements"})
		return
	}

	var placements []bson.M
	if err = cursor.All(ctx, &placements); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode placements"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"companyWisePlacements": placements,
		"totalCompanies":        len(placements),
		"generatedAt":           time.Now(),
	})
}

func (dc *Handler) GetDashboardByRole(c *gin.Context) {

	roleFromToken, exists := c.Get("userRole")
	if !exists {
		c.JSON(http.StatusForbidden, gin.H{"error": "Role not found in token"})
		return
	}
	if c.Param("role") != roleFromToken {
		c.JSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this role's data"})
		return
	}

	switch roleFromToken {
	case "student":
		dc.getStudentDashboard(c)
	case "tpo":
		dc.getTpoDashboard(c)
	case "rec":
		dc.getRecruiterDashboard(c)
	case "admin":
		dc.getAdminDashboard(c)
	default:
		c.JSON(http.StatusForbidden, gin.H{"error": "Dashboard not available for this role"})
	}
}

func (dc *Handler) GetPlacementTrends(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{"status": "selected"},
		},
		{"$lookup": bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "_scope_student"}},
		{"$unwind": "$_scope_student"},
		{"$match": bson.M{"_scope_student.role": "student", "_scope_student.department": department}},
		{
			"$group": bson.M{
				"_id": bson.M{
					"year":  bson.M{"$year": "$applied_on"},
					"month": bson.M{"$month": "$applied_on"},
				},
				"placementCount": bson.M{"$sum": 1},
			},
		},
		{
			"$sort": bson.M{"_id.year": 1, "_id.month": 1},
		},
	}

	cursor, err := dc.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch placement trends"})
		return
	}

	var trends []bson.M
	if err = cursor.All(ctx, &trends); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode trends"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"placementTrends": trends,
		"generatedAt":     time.Now(),
	})
}

func (dc *Handler) GetRecStats(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	recruiterID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid recruiter ID"})
		return
	}

	var recruiter models.User
	if err := dc.UserCollection.FindOne(ctx, bson.M{"_id": recruiterID}).Decode(&recruiter); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recruiter not found"})
		return
	}

	if recruiter.CompanyID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No company associated"})
		return
	}

	companyId := *recruiter.CompanyID

	jobCursor, err := dc.JobCollection.Find(ctx, bson.M{"company_name.companyId": companyId})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch jobs"})
		return
	}
	var jobs []models.Job
	if err := jobCursor.All(ctx, &jobs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode jobs"})
		return
	}
	var jobIDs []primitive.ObjectID
	for _, j := range jobs {
		jobIDs = append(jobIDs, j.ID)
	}

	quality := gin.H{"cgpaBands": []gin.H{}, "topDepartments": []gin.H{}}
	funnel := gin.H{}
	availability := gin.H{}
	skillFit := []gin.H{}

	applicationVelocity := []gin.H{}
	pipelineAging := gin.H{}
	var resumeRecency gin.H

	if len(jobIDs) > 0 {

		qPipeline := []bson.M{
			{"$match": bson.M{"job_id": bson.M{"$in": jobIDs}}},
			{"$lookup": bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "student"}},
			{"$unwind": "$student"},
			{"$project": bson.M{"cgpa": "$student.cgpa", "department": "$student.department"}},
			{"$group": bson.M{"_id": "$department", "count": bson.M{"$sum": 1}}},
			{"$sort": bson.M{"count": -1}},
			{"$limit": 5},
		}
		cur, err := dc.ApplicationCollection.Aggregate(ctx, qPipeline)
		if err == nil {
			var deps []bson.M
			if err := cur.All(ctx, &deps); err == nil {
				var tops []gin.H
				for _, d := range deps {
					tops = append(tops, gin.H{"department": d["_id"], "count": d["count"]})
				}
				quality["topDepartments"] = tops
			}
		}

		cgpaPipeline := []bson.M{
			{"$match": bson.M{"job_id": bson.M{"$in": jobIDs}}},
			{"$lookup": bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "student"}},
			{"$unwind": "$student"},
			{"$project": bson.M{"cgpa": "$student.cgpa"}},
			{"$bucket": bson.M{"groupBy": "$cgpa", "boundaries": []interface{}{0, 6.0, 7.5, 8.5, 10}, "default": "Unknown", "output": bson.M{"count": bson.M{"$sum": 1}}}},
		}
		cur2, err := dc.ApplicationCollection.Aggregate(ctx, cgpaPipeline)
		if err == nil {
			var bands []bson.M
			if err := cur2.All(ctx, &bands); err == nil {
				var out []gin.H
				for _, b := range bands {
					out = append(out, gin.H{"band": b["_id"], "count": b["count"]})
				}
				quality["cgpaBands"] = out
			}
		}

		funnelPipeline := []bson.M{
			{"$match": bson.M{"job_id": bson.M{"$in": jobIDs}}},
			{"$group": bson.M{"_id": "$status", "count": bson.M{"$sum": 1}}},
		}
		cur3, err := dc.ApplicationCollection.Aggregate(ctx, funnelPipeline)
		if err == nil {
			var groups []bson.M
			if err := cur3.All(ctx, &groups); err == nil {

				totalApplications := int64(0)
				counts := map[string]int64{}
				for _, g := range groups {
					status := "unknown"
					if s, ok := g["_id"].(string); ok {
						status = s
					}
					var cntInt int64
					if cnt, ok := g["count"].(int32); ok {
						cntInt = int64(cnt)
					} else if cnt64, ok := g["count"].(int64); ok {
						cntInt = cnt64
					}
					counts[status] = cntInt
					totalApplications += cntInt
				}

				var funnelArr []gin.H
				for _, st := range []string{"applied", "shortlisted", "interviewed", "selected", "rejected"} {
					cnt := counts[st]
					pct := 0.0
					if totalApplications > 0 {
						pct = (float64(cnt) / float64(totalApplications)) * 100.0
					}
					funnelArr = append(funnelArr, gin.H{"status": st, "count": cnt, "percent": math.Round(pct*100) / 100})
				}
				funnel = gin.H{"total": totalApplications, "series": funnelArr}
			}
		}

		availPipeline := []bson.M{
			{"$match": bson.M{"job_id": bson.M{"$in": jobIDs}}},
			{"$lookup": bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "student"}},
			{"$unwind": "$student"},
			{"$group": bson.M{"_id": "$student.placedStatus", "count": bson.M{"$sum": 1}}},
		}
		cur4, err := dc.ApplicationCollection.Aggregate(ctx, availPipeline)
		if err == nil {
			var av []bson.M
			if err := cur4.All(ctx, &av); err == nil {
				for _, v := range av {
					key := "unknown"
					if k, ok := v["_id"].(string); ok && k != "" {
						key = k
					}
					if cnt, ok := v["count"].(int32); ok {
						availability[key] = cnt
					} else if cnt64, ok := v["count"].(int64); ok {
						availability[key] = cnt64
					}
				}
			}
		}

		skillPipeline := []bson.M{
			{"$match": bson.M{"company_name.companyId": companyId}},
			{"$project": bson.M{"skills": "$eligibility.skills"}},
			{"$unwind": "$skills"},
			{"$group": bson.M{"_id": "$skills", "jobsRequesting": bson.M{"$sum": 1}}},
			{"$sort": bson.M{"jobsRequesting": -1}},
			{"$limit": 5},
		}
		cur5, err := dc.JobCollection.Aggregate(ctx, skillPipeline)
		if err == nil {
			var skills []bson.M
			if err := cur5.All(ctx, &skills); err == nil {
				for _, s := range skills {
					skillName := ""
					if sn, ok := s["_id"].(string); ok {
						skillName = sn
					}
					jobsReq := int64(0)
					if jr, ok := s["jobsRequesting"].(int32); ok {
						jobsReq = int64(jr)
					} else if jr64, ok := s["jobsRequesting"].(int64); ok {
						jobsReq = jr64
					}

					jobMatchCursor, _ := dc.JobCollection.Find(ctx, bson.M{"company_name.companyId": companyId, "eligibility.skills": skillName})
					var skillJobs []models.Job
					var skillJobIDs []primitive.ObjectID
					if jobMatchCursor != nil {
						_ = jobMatchCursor.All(ctx, &skillJobs)
						for _, sj := range skillJobs {
							skillJobIDs = append(skillJobIDs, sj.ID)
						}
					}
					applicantsApplied := int64(0)
					if len(skillJobIDs) > 0 {
						cnt, _ := dc.ApplicationCollection.CountDocuments(ctx, bson.M{"job_id": bson.M{"$in": skillJobIDs}})
						applicantsApplied = cnt
					}

					appMatch := []bson.M{
						{"$match": bson.M{"job_id": bson.M{"$in": jobIDs}}},
						{"$lookup": bson.M{"from": "users", "localField": "student_id", "foreignField": "_id", "as": "student"}},
						{"$unwind": "$student"},
						{"$match": bson.M{"student.skills": skillName}},
						{"$group": bson.M{"_id": nil, "count": bson.M{"$sum": 1}}},
					}
					curA, err := dc.ApplicationCollection.Aggregate(ctx, appMatch)
					applicantsHaving := int64(0)
					if err == nil {
						var arr []bson.M
						if err := curA.All(ctx, &arr); err == nil && len(arr) > 0 {
							if cval, ok := arr[0]["count"].(int32); ok {
								applicantsHaving = int64(cval)
							} else if c64, ok := arr[0]["count"].(int64); ok {
								applicantsHaving = c64
							}
						}
					}
					matchRate := 0.0
					if applicantsApplied > 0 {
						matchRate = float64(applicantsHaving) / float64(applicantsApplied)
					}
					skillFit = append(skillFit, gin.H{"skill": skillName, "jobsRequesting": jobsReq, "applicantsApplied": applicantsApplied, "applicantsHavingSkill": applicantsHaving, "matchRate": math.Round(matchRate*10000) / 100})
				}
			}
		}

		velPipeline := []bson.M{
			{"$match": bson.M{"job_id": bson.M{"$in": jobIDs}}},
			{"$project": bson.M{"day": bson.M{"$dateToString": bson.M{"format": "%Y-%m-%d", "date": "$applied_on"}}}},
			{"$group": bson.M{"_id": "$day", "count": bson.M{"$sum": 1}}},
			{"$sort": bson.M{"_id": -1}},
			{"$limit": 7},
		}
		curV, err := dc.ApplicationCollection.Aggregate(ctx, velPipeline)
		if err == nil {
			var rows []bson.M
			if err := curV.All(ctx, &rows); err == nil {
				for i := len(rows) - 1; i >= 0; i-- {
					r := rows[i]
					day := ""
					if d, ok := r["_id"].(string); ok {
						day = d
					}
					cnt := int64(0)
					if v, ok := r["count"].(int32); ok {
						cnt = int64(v)
					} else if v64, ok := r["count"].(int64); ok {
						cnt = v64
					}
					applicationVelocity = append(applicationVelocity, gin.H{"date": day, "count": cnt})
				}
			}
		}

		now := time.Now()
		cut7 := now.Add(-7 * 24 * time.Hour)
		cut14 := now.Add(-14 * 24 * time.Hour)
		cut30 := now.Add(-30 * 24 * time.Hour)
		terminal := []string{"selected", "rejected"}

		filterBase := bson.M{"job_id": bson.M{"$in": jobIDs}, "status": bson.M{"$nin": terminal}}

		f30 := bson.M{"updated_on": bson.M{"$lt": cut30}}
		cnt30, _ := dc.ApplicationCollection.CountDocuments(ctx, bson.M{"$and": []bson.M{filterBase, f30}})

		f14 := bson.M{"updated_on": bson.M{"$lt": cut14}}
		cnt14, _ := dc.ApplicationCollection.CountDocuments(ctx, bson.M{"$and": []bson.M{filterBase, f14}})

		f7 := bson.M{"updated_on": bson.M{"$lt": cut7}}
		cnt7, _ := dc.ApplicationCollection.CountDocuments(ctx, bson.M{"$and": []bson.M{filterBase, f7}})

		pipelineAging = gin.H{"stale7": cnt7, "stale14": cnt14, "stale30": cnt30}

		distinctRes, _ := dc.ApplicationCollection.Distinct(ctx, "resume_id", bson.M{"job_id": bson.M{"$in": jobIDs}})
		var resumeIDs []primitive.ObjectID
		for _, id := range distinctRes {
			if oid, ok := id.(primitive.ObjectID); ok {
				resumeIDs = append(resumeIDs, oid)
			}
		}
		totalResumes := int64(len(resumeIDs))
		parsedComplete := int64(0)
		recentUploads := []gin.H{}
		if totalResumes > 0 {
			parsedComplete, _ = dc.ResumeCollection.CountDocuments(ctx, bson.M{"_id": bson.M{"$in": resumeIDs}, "parsedData.skills": bson.M{"$exists": true, "$ne": []interface{}{}}})

			seven := time.Now().Add(-7 * 24 * time.Hour)
			recentPipeline := []bson.M{
				{"$match": bson.M{"_id": bson.M{"$in": resumeIDs}, "created_at": bson.M{"$gte": seven}}},
				{"$project": bson.M{"day": bson.M{"$dateToString": bson.M{"format": "%Y-%m-%d", "date": "$created_at"}}}},
				{"$group": bson.M{"_id": "$day", "count": bson.M{"$sum": 1}}},
				{"$sort": bson.M{"_id": 1}},
			}
			curR, err := dc.ResumeCollection.Aggregate(ctx, recentPipeline)
			if err == nil {
				var rows []bson.M
				if err := curR.All(ctx, &rows); err == nil {
					for _, r := range rows {
						day := ""
						if d, ok := r["_id"].(string); ok {
							day = d
						}
						cnt := int64(0)
						if v, ok := r["count"].(int32); ok {
							cnt = int64(v)
						} else if v64, ok := r["count"].(int64); ok {
							cnt = v64
						}
						recentUploads = append(recentUploads, gin.H{"date": day, "count": cnt})
					}
				}
			}
		}
		resumeRecency := gin.H{"totalResumes": totalResumes, "parsedComplete": parsedComplete, "parsedCompletePct": 0.0, "recentUploads": recentUploads}
		if totalResumes > 0 {
			resumeRecency["parsedCompletePct"] = (float64(parsedComplete) / float64(totalResumes)) * 100.0
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"cgpaBands":           quality["cgpaBands"],
		"topDepartments":      quality["topDepartments"],
		"skillFit":            skillFit,
		"funnel":              funnel,
		"applicationVelocity": applicationVelocity,
		"pipelineAging":       pipelineAging,
		"resumeRecency":       resumeRecency,
	})
}

func (dc *Handler) GetSalaryAnalytics(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	pipeline := []bson.M{
		{
			"$match": bson.M{"status": "selected"},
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
			"$unwind": "$student",
		},
		{"$match": bson.M{"student.role": "student", "student.department": department}},
		{
			"$unwind": "$job",
		},
		{
			"$addFields": bson.M{
				"salaryAmount": bson.M{
					"$convert": bson.M{
						"input": bson.M{"$arrayElemAt": []interface{}{bson.M{"$split": []interface{}{bson.M{"$ifNull": []interface{}{"$job.salary_range", ""}}, " "}}, 0}},
						"to":    "double", "onError": nil, "onNull": nil,
					},
				},
			},
		},
		{
			"$group": bson.M{
				"_id": "$student.department",
				"averageSalary": bson.M{
					"$avg": "$salaryAmount",
				},
				"maxSalary": bson.M{
					"$max": "$salaryAmount",
				},
				"minSalary": bson.M{
					"$min": "$salaryAmount",
				},
				"placementCount": bson.M{"$sum": 1},
			},
		},
		{
			"$sort": bson.M{"averageSalary": -1},
		},
	}

	cursor, err := dc.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch salary analytics"})
		return
	}

	var salaryData []bson.M
	if err = cursor.All(ctx, &salaryData); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode salary data"})
		return
	}

	salaryByDepartment := make([]gin.H, 0, len(salaryData))
	for _, row := range salaryData {
		salaryByDepartment = append(salaryByDepartment, gin.H{
			"department":     row["_id"],
			"averageSalary":  fmt.Sprint(row["averageSalary"]),
			"placementCount": row["placementCount"],
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"salaryByDepartment": salaryByDepartment,
		"actualData":         salaryData,
		"generatedAt":        time.Now(),
	})
}

func (dc *Handler) GetTPOAnalyticsDashboard(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	deptPipeline := []bson.M{
		{"$match": bson.M{"role": "student", "department": department}},
		{"$group": bson.M{
			"_id":      "$department",
			"total":    bson.M{"$sum": 1},
			"placed":   bson.M{"$sum": bson.M{"$cond": []interface{}{bson.M{"$eq": []interface{}{"$placedStatus", "Placed"}}, 1, 0}}},
			"unplaced": bson.M{"$sum": bson.M{"$cond": []interface{}{bson.M{"$ne": []interface{}{"$placedStatus", "Placed"}}, 1, 0}}},
		}},
		{"$project": bson.M{
			"department":    "$_id",
			"total":         1,
			"placed":        1,
			"unplaced":      1,
			"placementRate": bson.M{"$cond": []interface{}{bson.M{"$eq": []interface{}{"$total", 0}}, 0, bson.M{"$multiply": []interface{}{bson.M{"$divide": []interface{}{"$placed", "$total"}}, 100}}}},
		}},
	}
	cur, err := dc.UserCollection.Aggregate(ctx, deptPipeline)
	departments := []bson.M{}
	if err == nil {
		_ = cur.All(ctx, &departments)
	}

	companyPipeline := []bson.M{
		{"$match": bson.M{"role": "student", "department": department, "placedStatus": "Placed", "company": bson.M{"$exists": true, "$ne": ""}}},
		{"$group": bson.M{"_id": "$company", "count": bson.M{"$sum": 1}}},
		{"$sort": bson.M{"count": -1}},
	}
	cur, err = dc.UserCollection.Aggregate(ctx, companyPipeline)
	companies := []bson.M{}
	if err == nil {
		_ = cur.All(ctx, &companies)
	}

	jobDrivePipeline := []bson.M{
		{"$match": placement.DepartmentDriveFilter(department)},
		{"$group": bson.M{
			"_id":       bson.M{"$literal": department},
			"jobDrives": bson.M{"$sum": 1},
		}},
	}
	cur, err = dc.JobCollection.Aggregate(ctx, jobDrivePipeline)
	jobDrives := []bson.M{}
	if err == nil {
		_ = cur.All(ctx, &jobDrives)
	}

	salaryPipeline := []bson.M{
		{"$match": bson.M{"role": "student", "department": department, "placedStatus": "Placed", "salary": bson.M{"$exists": true, "$ne": ""}}},
		{"$group": bson.M{
			"_id":       nil,
			"minSalary": bson.M{"$min": "$salary"},
			"maxSalary": bson.M{"$max": "$salary"},
			"avgSalary": bson.M{"$avg": "$salary"},
		}},
	}
	cur, err = dc.UserCollection.Aggregate(ctx, salaryPipeline)
	salaryStats := []bson.M{}
	if err == nil {
		_ = cur.All(ctx, &salaryStats)
	}

	batchPipeline := []bson.M{
		{"$match": bson.M{"role": "student", "department": department}},
		{"$group": bson.M{
			"_id":    "$graduationYear",
			"total":  bson.M{"$sum": 1},
			"placed": bson.M{"$sum": bson.M{"$cond": []interface{}{bson.M{"$eq": []interface{}{"$placedStatus", "Placed"}}, 1, 0}}},
		}},
		{"$sort": bson.M{"_id": 1}},
	}
	cur, err = dc.UserCollection.Aggregate(ctx, batchPipeline)
	batchTrends := []bson.M{}
	if err == nil {
		_ = cur.All(ctx, &batchTrends)
	}

	skillsPipeline := []bson.M{
		{"$match": bson.M{"role": "student", "department": department, "placedStatus": "Placed", "skills": bson.M{"$exists": true, "$ne": []interface{}{}}}},
		{"$unwind": "$skills"},
		{"$group": bson.M{"_id": "$skills", "count": bson.M{"$sum": 1}}},
		{"$sort": bson.M{"count": -1}},
		{"$limit": 10},
	}
	cur, err = dc.UserCollection.Aggregate(ctx, skillsPipeline)
	topSkills := []bson.M{}
	if err == nil {
		_ = cur.All(ctx, &topSkills)
	}

	appSuccessPipeline := []bson.M{
		{"$match": bson.M{"role": "student", "department": department}},
		{"$group": bson.M{
			"_id":          "$department",
			"applications": bson.M{"$sum": 1},
			"placed":       bson.M{"$sum": bson.M{"$cond": []interface{}{bson.M{"$eq": []interface{}{"$placedStatus", "Placed"}}, 1, 0}}},
		}},
	}
	cur, err = dc.UserCollection.Aggregate(ctx, appSuccessPipeline)
	appSuccess := []bson.M{}
	if err == nil {
		_ = cur.All(ctx, &appSuccess)
	}

	genderPipeline := []bson.M{
		{"$match": bson.M{"role": "student", "department": department, "placedStatus": "Placed", "gender": bson.M{"$exists": true, "$ne": ""}}},
		{"$group": bson.M{"_id": "$gender", "count": bson.M{"$sum": 1}}},
	}
	cur, err = dc.UserCollection.Aggregate(ctx, genderPipeline)
	genderStats := []bson.M{}
	if err == nil {
		_ = cur.All(ctx, &genderStats)
	}

	placementTimeline := gin.H{"averageDaysToPlacement": nil}

	c.JSON(200, gin.H{
		"departments":        departments,
		"companies":          companies,
		"jobDrives":          jobDrives,
		"salaryStats":        salaryStats,
		"batchTrends":        batchTrends,
		"topSkills":          topSkills,
		"applicationSuccess": appSuccess,
		"genderStats":        genderStats,
		"placementTimeline":  placementTimeline,
	})
}

func (dc *Handler) generateApplicationReport(c *gin.Context, ctx context.Context, req struct {
	ReportType string `json:"reportType" binding:"required"`
	Department string `json:"department,omitempty"`
	StartDate  string `json:"startDate,omitempty"`
	EndDate    string `json:"endDate,omitempty"`
}) {
	pipeline := []bson.M{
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
			"$unwind": "$student",
		},
		{
			"$unwind": "$job",
		},
	}

	if req.StartDate != "" && req.EndDate != "" {
		startDate, _ := time.Parse("2006-01-02", req.StartDate)
		endDate, _ := time.Parse("2006-01-02", req.EndDate)

		pipeline = append(pipeline, bson.M{
			"$match": bson.M{
				"applied_on": bson.M{
					"$gte": startDate,
					"$lte": endDate,
				},
			},
		})
	}

	if req.Department != "" {
		pipeline = append(pipeline, bson.M{
			"$match": bson.M{"student.role": "student", "student.department": req.Department},
		})
	}
	pipeline = append(pipeline, bson.M{"$project": bson.M{"student.passwordHash": 0, "student.notifications": 0}})

	cursor, err := dc.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate application report"})
		return
	}

	var applications []bson.M
	if err = cursor.All(ctx, &applications); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode application report"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"reportType":        "applications",
		"department":        req.Department,
		"totalApplications": len(applications),
		"applications":      applications,
		"generatedAt":       time.Now(),
	})
}

func (dc *Handler) generateCompanyReport(c *gin.Context, ctx context.Context, req struct {
	ReportType string `json:"reportType" binding:"required"`
	Department string `json:"department,omitempty"`
	StartDate  string `json:"startDate,omitempty"`
	EndDate    string `json:"endDate,omitempty"`
}) {
	pipeline := []bson.M{
		{
			"$lookup": bson.M{
				"from":         "jobs",
				"localField":   "_id",
				"foreignField": "company_name.companyId",
				"as":           "jobs",
			},
		},
		{
			"$addFields": bson.M{"jobs": bson.M{"$filter": bson.M{
				"input": "$jobs", "as": "job", "cond": bson.M{"$or": []interface{}{
					bson.M{"$eq": []interface{}{bson.M{"$ifNull": []interface{}{"$$job.eligibility.course", nil}}, nil}},
					bson.M{"$eq": []interface{}{"$$job.eligibility.course", []interface{}{}}},
					bson.M{"$eq": []interface{}{"$$job.eligibility.course", bson.M{"$literal": req.Department}}},
					bson.M{"$in": []interface{}{bson.M{"$literal": req.Department}, bson.M{"$cond": []interface{}{bson.M{"$isArray": "$$job.eligibility.course"}, "$$job.eligibility.course", []interface{}{}}}}},
				}},
			}}},
		},
		{"$match": bson.M{"jobs.0": bson.M{"$exists": true}}},
		{
			"$addFields": bson.M{
				"totalJobs": bson.M{"$size": "$jobs"},
				"activeJobs": bson.M{
					"$size": bson.M{
						"$filter": bson.M{
							"input": "$jobs",
							"cond":  bson.M{"$eq": []interface{}{"$$this.status", "open"}},
						},
					},
				},
			},
		},
	}

	cursor, err := dc.CompanyCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate company report"})
		return
	}

	var companies []bson.M
	if err = cursor.All(ctx, &companies); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode company report"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"reportType":     "companies",
		"totalCompanies": len(companies),
		"companies":      companies,
		"generatedAt":    time.Now(),
	})
}

func (dc *Handler) generatePlacementReport(c *gin.Context, ctx context.Context, req struct {
	ReportType string `json:"reportType" binding:"required"`
	Department string `json:"department,omitempty"`
	StartDate  string `json:"startDate,omitempty"`
	EndDate    string `json:"endDate,omitempty"`
}) {

	pipeline := []bson.M{
		{
			"$lookup": bson.M{
				"from":         "applications",
				"localField":   "_id",
				"foreignField": "student_id",
				"as":           "applications",
			},
		},
		{
			"$lookup": bson.M{
				"from":         "jobs",
				"localField":   "applications.job_id",
				"foreignField": "_id",
				"as":           "jobs",
			},
		},
		{
			"$addFields": bson.M{
				"placedApplications": bson.M{
					"$filter": bson.M{
						"input": "$applications",
						"cond":  bson.M{"$eq": []interface{}{"$$this.status", "selected"}},
					},
				},
			},
		},
		{
			"$addFields": bson.M{
				"isPlaced": bson.M{"$gt": []interface{}{bson.M{"$size": "$placedApplications"}, 0}},
			},
		},
	}

	if req.Department != "" {
		pipeline = append([]bson.M{
			{"$match": bson.M{"role": "student", "department": req.Department}},
		}, pipeline...)
	} else {
		pipeline = append([]bson.M{
			{"$match": bson.M{"role": "student"}},
		}, pipeline...)
	}

	cursor, err := dc.UserCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate placement report"})
		return
	}

	var results []bson.M
	if err = cursor.All(ctx, &results); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode placement report"})
		return
	}

	totalStudents := len(results)
	placedStudents := 0
	var placedStudentsList []gin.H

	for _, student := range results {
		if isPlaced, ok := student["isPlaced"].(bool); ok && isPlaced {
			placedStudents++
			placedStudentsList = append(placedStudentsList, gin.H{
				"name":       student["firstName"].(string) + " " + student["lastName"].(string),
				"email":      student["email"],
				"department": student["department"],
				"cgpa":       student["cgpa"],
			})
		}
	}

	placementRate := 0.0
	if totalStudents > 0 {
		placementRate = float64(placedStudents) / float64(totalStudents) * 100
	}

	c.JSON(http.StatusOK, gin.H{
		"reportType":         "placement",
		"department":         req.Department,
		"totalStudents":      totalStudents,
		"placedStudents":     placedStudents,
		"placementRate":      placementRate,
		"placedStudentsList": placedStudentsList,
		"generatedAt":        time.Now(),
	})
}

func (dc *Handler) getAdminDashboard(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	adminID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var admin models.User
	err = dc.UserCollection.FindOne(ctx, bson.M{"_id": adminID}).Decode(&admin)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Admin not found"})
		return
	}

	totalStudents, _ := dc.UserCollection.CountDocuments(ctx, bson.M{"role": "student"})
	totalCompanies, _ := dc.UserCollection.Database().Collection("companies").CountDocuments(ctx, bson.M{})
	totalJobs, _ := dc.JobCollection.CountDocuments(ctx, bson.M{})
	totalApplications, _ := dc.ApplicationCollection.CountDocuments(ctx, bson.M{})
	placedStudents, _ := dc.UserCollection.CountDocuments(ctx, bson.M{"role": "student", "placedStatus": "Placed"})
	activeJobs, _ := dc.JobCollection.CountDocuments(ctx, bson.M{"status": "open"})

	c.JSON(http.StatusOK, gin.H{
		"admin": gin.H{
			"id":        admin.ID,
			"firstName": admin.FirstName,
			"lastName":  admin.LastName,
			"email":     admin.Email,
			"role":      admin.Role,
		},
		"stats": gin.H{
			"totalStudents":     totalStudents,
			"placedStudents":    placedStudents,
			"totalCompanies":    totalCompanies,
			"totalJobs":         totalJobs,
			"activeJobs":        activeJobs,
			"totalApplications": totalApplications,
		},
	})
}

func (dc *Handler) getRecruiterDashboard(c *gin.Context) {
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
			"company": nil,
			"overview": gin.H{
				"totalJobDrives":    0,
				"activeJobDrives":   0,
				"totalApplications": 0,
				"totalShortlisted":  0,
				"totalRejected":     0,
			},
			"recentJobDrives": []gin.H{},
			"recruiterName":   recruiter.FirstName + " " + recruiter.LastName,
			"message":         "No company associated. Please contact admin to associate your account with a company.",
		})
		return
	}

	var company models.Company
	err = dc.CompanyCollection.FindOne(ctx, bson.M{"_id": *recruiter.CompanyID}).Decode(&company)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"company": gin.H{
				"id":   *recruiter.CompanyID,
				"name": "Company Not Found",
			},
			"overview": gin.H{
				"totalJobDrives":    0,
				"activeJobDrives":   0,
				"totalApplications": 0,
				"totalShortlisted":  0,
				"totalRejected":     0,
			},
			"recentJobDrives": []gin.H{},
			"recruiterName":   recruiter.FirstName + " " + recruiter.LastName,
			"message":         "Company details not found. Please contact admin.",
		})
		return
	}

	jobDrives, err := dc.JobCollection.Find(ctx, bson.M{"company_name.companyId": *recruiter.CompanyID})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch job drives"})
		return
	}

	var jobs []models.Job
	if err = jobDrives.All(ctx, &jobs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode job drives"})
		return
	}

	var jobIDs []primitive.ObjectID
	for _, job := range jobs {
		jobIDs = append(jobIDs, job.ID)
	}

	totalJobDrives := len(jobs)
	activeJobDrives := 0
	totalApplications := int64(0)
	totalShortlisted := int64(0)
	totalRejected := int64(0)

	for _, job := range jobs {
		if job.Status == "open" {
			activeJobDrives++
		}
	}

	if len(jobIDs) > 0 {

		totalApplications, err = dc.ApplicationCollection.CountDocuments(ctx, bson.M{"job_id": bson.M{"$in": jobIDs}})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch total applications"})
			return
		}

		totalShortlisted, err = dc.ApplicationCollection.CountDocuments(ctx, bson.M{
			"job_id": bson.M{"$in": jobIDs},
			"status": "shortlisted",
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch shortlisted applications"})
			return
		}

		totalRejected, err = dc.ApplicationCollection.CountDocuments(ctx, bson.M{
			"job_id": bson.M{"$in": jobIDs},
			"status": "rejected",
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch rejected applications"})
			return
		}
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
				"rejectedCount": bson.M{
					"$size": bson.M{
						"$filter": bson.M{
							"input": "$applications",
							"cond":  bson.M{"$eq": []interface{}{"$$this.status", "rejected"}},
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
			"$project": bson.M{
				"_id":                  1,
				"position":             1,
				"status":               1,
				"created_at":           1,
				"application_deadline": 1,
				"salary_range":         1,
				"totalApplications":    1,
				"shortlistedCount":     1,
				"rejectedCount":        1,
				"selectedCount":        1,
			},
		},
		{
			"$sort": bson.M{"created_at": -1},
		},
		{
			"$limit": 5,
		},
	}

	cursor, err := dc.JobCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch job drive details"})
		return
	}

	var recentJobDrives []bson.M
	if err = cursor.All(ctx, &recentJobDrives); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode job drive details"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"company": gin.H{
			"id":          company.ID,
			"name":        company.Name,
			"industry":    company.Industry,
			"description": company.Description,
			"website":     company.Website,
		},
		"overview": gin.H{
			"totalJobDrives":    totalJobDrives,
			"activeJobDrives":   activeJobDrives,
			"totalApplications": totalApplications,
			"totalShortlisted":  totalShortlisted,
			"totalRejected":     totalRejected,
		},
		"recentJobDrives": recentJobDrives,
		"recruiterName":   recruiter.FirstName + " " + recruiter.LastName,
	})
}

func (dc *Handler) getStudentDashboard(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	studentID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	appliedCount, _ := dc.ApplicationCollection.CountDocuments(ctx, bson.M{"student_id": studentID})
	shortlistedCount, _ := dc.ApplicationCollection.CountDocuments(ctx, bson.M{"student_id": studentID, "status": "shortlisted"})
	offeredCount, _ := dc.ApplicationCollection.CountDocuments(ctx, bson.M{"student_id": studentID, "status": "offered"})
	summary := gin.H{"applied": appliedCount, "shortlisted": shortlistedCount, "offered": offeredCount}

	deadlineFilter := bson.M{"status": "open", "application_deadline": bson.M{"$gt": time.Now()}}
	deadlineOpts := options.Find().SetSort(bson.D{{Key: "application_deadline", Value: 1}}).SetLimit(3)
	cursor, err := dc.JobCollection.Find(ctx, deadlineFilter, deadlineOpts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch upcoming deadlines"})
		return
	}
	var deadlines []models.Job
	if err = cursor.All(ctx, &deadlines); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode deadlines"})
		return
	}

	if deadlines == nil {
		deadlines = []models.Job{}
	}

	var user models.User
	if err := dc.UserCollection.FindOne(ctx, bson.M{"_id": studentID}).Decode(&user); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not retrieve user data for recommendations"})
		return
	}

	var skills []string

	if len(user.ActiveResumeID) > 0 {
		var resume models.Resume
		if err := dc.ResumeCollection.FindOne(ctx, bson.M{"_id": user.ActiveResumeID[0]}).Decode(&resume); err == nil {
			skills = resume.ParsedData.Skills

			if skills == nil {
				skills = []string{}
			}
		}
	}

	if skills == nil {
		skills = user.Skills
		if skills == nil {
			skills = []string{}
		}
	}

	if len(user.Skills) > 0 {

		skillsMap := make(map[string]bool)
		for _, skill := range skills {
			skillsMap[skill] = true
		}
		for _, skill := range user.Skills {
			if !skillsMap[skill] {
				skills = append(skills, skill)
			}
		}
	}

	appliedJobsCursor, err := dc.ApplicationCollection.Find(ctx, bson.M{"student_id": studentID}, options.Find().SetProjection(bson.M{"job_id": 1}))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch applied jobs"})
		return
	}
	var appliedJobs []struct {
		JobID primitive.ObjectID `bson:"job_id"`
	}
	if err = appliedJobsCursor.All(ctx, &appliedJobs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode applied jobs"})
		return
	}

	appliedJobIDs := make([]primitive.ObjectID, len(appliedJobs))
	for i, app := range appliedJobs {
		appliedJobIDs[i] = app.JobID
	}

	recFilter := bson.M{"status": "open"}

	if len(appliedJobIDs) > 0 {
		recFilter["_id"] = bson.M{"$nin": appliedJobIDs}
	}
	if user.Department != nil {
		recFilter["eligibility.course"] = bson.M{"$in": []string{*user.Department}}
	}
	if len(skills) > 0 {
		recFilter["eligibility.skills"] = bson.M{"$in": skills}
	}
	if user.CGPA != nil {
		recFilter["eligibility.min_cgpa"] = bson.M{"$lte": *user.CGPA}
	}

	recOpts := options.Find().SetLimit(3)
	cursor, err = dc.JobCollection.Find(ctx, recFilter, recOpts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch recommended jobs"})
		return
	}
	var recommendations []models.Job
	if err = cursor.All(ctx, &recommendations); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode recommendations"})
		return
	}

	if recommendations == nil {
		recommendations = []models.Job{}
	}

	userName := user.FirstName + " " + user.LastName

	c.JSON(http.StatusOK, gin.H{
		"summary":         summary,
		"deadlines":       deadlines,
		"recommendations": recommendations,
		"userName":        userName,
	})
}

func (dc *Handler) getTpoDashboard(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	department, ok := identity.TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	totalStudents, err := dc.UserCollection.CountDocuments(ctx, bson.M{"role": "student", "department": department})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch total students count"})
		return
	}

	driveScope := placement.DepartmentDriveFilter(department)
	activeFilter := placement.DepartmentDriveFilter(department)
	activeFilter["status"] = "open"
	activeDrives, err := dc.JobCollection.CountDocuments(ctx, activeFilter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch active drives count"})
		return
	}

	companyIDs, err := dc.JobCollection.Distinct(ctx, "company_name.companyId", driveScope)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch companies count"})
		return
	}
	companiesOnboarded := len(companyIDs)

	totalApplications, err := dc.countDepartmentApplications(ctx, department, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch total applications"})
		return
	}

	shortlistedApplications, err := dc.countDepartmentApplications(ctx, department, "shortlisted")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch shortlisted applications"})
		return
	}

	offersReleased, err := dc.countDepartmentApplications(ctx, department, "selected")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch offers released"})
		return
	}

	pipeline := []bson.M{
		{"$match": bson.M{"role": "student", "department": department}},
		{
			"$lookup": bson.M{
				"from":         "applications",
				"localField":   "_id",
				"foreignField": "student_id",
				"as":           "applications",
			},
		},
		{
			"$addFields": bson.M{
				"hasOffer": bson.M{
					"$gt": []interface{}{
						bson.M{
							"$size": bson.M{
								"$filter": bson.M{
									"input": "$applications",
									"cond":  bson.M{"$eq": []interface{}{"$$this.status", "selected"}},
								},
							},
						},
						0,
					},
				},
			},
		},
		{
			"$group": bson.M{
				"_id":           "$department",
				"totalStudents": bson.M{"$sum": 1},
				"placedStudents": bson.M{
					"$sum": bson.M{
						"$cond": []interface{}{"$hasOffer", 1, 0},
					},
				},
			},
		},
		{
			"$addFields": bson.M{
				"placementRate": bson.M{
					"$round": []interface{}{
						bson.M{
							"$multiply": []interface{}{
								bson.M{"$divide": []interface{}{"$placedStudents", "$totalStudents"}},
								100,
							},
						},
						1,
					},
				},
			},
		},
		{
			"$sort": bson.M{"placementRate": -1},
		},
	}

	cursor, err := dc.UserCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to calculate placement rates"})
		return
	}

	var placementRates []bson.M
	if err = cursor.All(ctx, &placementRates); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode placement rates"})
		return
	}

	var departmentWisePlacement []gin.H
	for _, rate := range placementRates {
		if rate["_id"] != nil {
			departmentWisePlacement = append(departmentWisePlacement, gin.H{
				"department":     rate["_id"],
				"totalStudents":  rate["totalStudents"],
				"placedStudents": rate["placedStudents"],
				"placementRate":  rate["placementRate"],
			})
		}
	}

	recentActivitiesPipeline := []bson.M{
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
			"$unwind": "$student",
		},
		{"$match": bson.M{"student.role": "student", "student.department": department}},
		{
			"$unwind": "$job",
		},
		{
			"$sort": bson.M{"applied_on": -1},
		},
		{
			"$limit": 5,
		},
		{
			"$project": bson.M{
				"studentName": bson.M{"$concat": []interface{}{"$student.firstName", " ", "$student.lastName"}},
				"companyName": "$job.company_name.name",
				"position":    "$job.position",
				"status":      "$status",
				"appliedOn":   "$applied_on",
			},
		},
	}

	recentCursor, err := dc.ApplicationCollection.Aggregate(ctx, recentActivitiesPipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch recent activities"})
		return
	}

	var recentActivities []bson.M
	if err = recentCursor.All(ctx, &recentActivities); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode recent activities"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"overview": gin.H{
			"totalStudents":      totalStudents,
			"activeDrives":       activeDrives,
			"companiesOnboarded": companiesOnboarded,
		},
		"applicationStats": gin.H{
			"totalApplications":   totalApplications,
			"shortlistedStudents": shortlistedApplications,
			"offersReleased":      offersReleased,
		},
		"placementRateByDepartment": departmentWisePlacement,
		"recentActivities":          recentActivities,
	})
}
