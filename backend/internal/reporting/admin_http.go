package reporting

import (
	"context"
	"fmt"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"net/http"
	"time"
)

type AdminHandler struct{ adminService *AdminService }

func NewAdminHandler(db *mongo.Database) *AdminHandler {
	return &AdminHandler{adminService: NewAdminService(db)}
}
func (ac *AdminHandler) ExportReport(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()

	placementStats, err := ac.adminService.GetPlacementStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get placement stats", "details": err.Error()})
		return
	}

	companyAnalytics, err := ac.adminService.GetCompanyAnalytics()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get company analytics", "details": err.Error()})
		return
	}

	jobsCol := ac.adminService.UserCollection().Database().Collection("jobs")
	jobCursor, err := jobsCol.Find(ctx, bson.M{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch job postings", "details": err.Error()})
		return
	}

	jobRolesOffered := make(map[string]int)
	jobRolesByCompany := make(map[string]map[string]int)
	totalJobPostings := 0

	for jobCursor.Next(ctx) {
		var job bson.M
		if err := jobCursor.Decode(&job); err != nil {
			continue
		}

		position := ""
		companyName := ""

		if v, ok := job["position"].(string); ok {
			position = v
			jobRolesOffered[position]++
		}

		if companyData, ok := job["company_name"].(bson.M); ok {
			if name, ok := companyData["name"].(string); ok {
				companyName = name
			}
		} else if companyData, ok := job["company_name"].(map[string]interface{}); ok {
			if name, ok := companyData["name"].(string); ok {
				companyName = name
			}
		}

		if companyName != "" && position != "" {
			if jobRolesByCompany[companyName] == nil {
				jobRolesByCompany[companyName] = make(map[string]int)
			}
			jobRolesByCompany[companyName][position]++
		}

		totalJobPostings++
	}
	jobCursor.Close(ctx)

	studentsByDept := make(map[string][]gin.H)
	filter := bson.M{"role": "student"}

	cursor, err := ac.adminService.UserCollection().Find(ctx, filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch students", "details": err.Error()})
		return
	}
	defer cursor.Close(ctx)

	totalStudents := 0
	placedCount := 0
	unplacedCount := 0
	cgpaSum := 0.0
	cgpaCount := 0
	genderCount := make(map[string]int)
	skillsFrequency := make(map[string]int)
	companyHires := make(map[string]int)
	roleDistribution := make(map[string]int)
	salaryRanges := make(map[string]int)

	for cursor.Next(ctx) {
		var s bson.M
		if err := cursor.Decode(&s); err != nil {
			continue
		}

		dept := "Unknown"
		if d, ok := s["department"].(string); ok && d != "" {
			dept = d
		} else if dptr, ok := s["department"].(*string); ok && dptr != nil {
			dept = *dptr
		}

		firstName := ""
		lastName := ""
		email := ""
		rollNumber := ""
		placedStatus := "Unplaced"
		company := ""
		role := ""
		salary := ""
		cgpa := 0.0
		gender := ""

		if v, ok := s["firstName"].(string); ok {
			firstName = v
		}
		if v, ok := s["lastName"].(string); ok {
			lastName = v
		}
		if v, ok := s["email"].(string); ok {
			email = v
		}
		if v, ok := s["rollNumber"].(string); ok {
			rollNumber = v
		}
		if v, ok := s["placedStatus"].(string); ok {
			placedStatus = v
		}
		if v, ok := s["gender"].(string); ok {
			gender = v
			genderCount[gender]++
		}
		if v, ok := s["cgpa"].(float64); ok {
			cgpa = v
			cgpaSum += v
			cgpaCount++
		} else if v, ok := s["cgpa"].(int); ok {
			cgpa = float64(v)
			cgpaSum += cgpa
			cgpaCount++
		}

		if skills, ok := s["skills"].([]interface{}); ok {
			for _, skill := range skills {
				if skillStr, ok := skill.(string); ok {
					skillsFrequency[skillStr]++
				}
			}
		} else if skills, ok := s["skills"].([]string); ok {
			for _, skill := range skills {
				skillsFrequency[skill]++
			}
		}

		if placedStatus == "Placed" {
			placedCount++
			if v, ok := s["company"].(string); ok {
				company = v
				companyHires[company]++
			}
			if v, ok := s["role"].(string); ok {
				role = v
				roleDistribution[role]++
			}
			if v, ok := s["salary"].(string); ok {
				salary = v
				var salaryNum float64
				fmt.Sscanf(salary, "%f", &salaryNum)
				if salaryNum < 10 {
					salaryRanges["<10 LPA"]++
				} else if salaryNum < 15 {
					salaryRanges["10-15 LPA"]++
				} else if salaryNum < 20 {
					salaryRanges["15-20 LPA"]++
				} else if salaryNum >= 20 {
					salaryRanges["20+ LPA"]++
				}
			} else if v, ok := s["salary"].(float64); ok {
				salary = fmt.Sprintf("%.2f", v)
				if v < 10 {
					salaryRanges["<10 LPA"]++
				} else if v < 15 {
					salaryRanges["10-15 LPA"]++
				} else if v < 20 {
					salaryRanges["15-20 LPA"]++
				} else if v >= 20 {
					salaryRanges["20+ LPA"]++
				}
			} else if v, ok := s["salary"].(int); ok {
				salary = fmt.Sprintf("%d", v)
				if v < 10 {
					salaryRanges["<10 LPA"]++
				} else if v < 15 {
					salaryRanges["10-15 LPA"]++
				} else if v < 20 {
					salaryRanges["15-20 LPA"]++
				} else if v >= 20 {
					salaryRanges["20+ LPA"]++
				}
			}
		} else {
			unplacedCount++
		}

		studentData := gin.H{
			"id":           s["_id"],
			"firstName":    firstName,
			"lastName":     lastName,
			"name":         firstName + " " + lastName,
			"email":        email,
			"rollNumber":   rollNumber,
			"placedStatus": placedStatus,
			"company":      company,
			"role":         role,
			"salary":       salary,
			"cgpa":         cgpa,
			"department":   dept,
			"gender":       gender,
		}

		studentsByDept[dept] = append(studentsByDept[dept], studentData)
		totalStudents++
	}

	deptSummary := make([]gin.H, 0)
	for dept, students := range studentsByDept {
		deptPlaced := 0
		deptUnplaced := 0
		deptCgpaSum := 0.0
		deptCgpaCount := 0

		for _, student := range students {
			if status, ok := student["placedStatus"].(string); ok && status == "Placed" {
				deptPlaced++
			} else {
				deptUnplaced++
			}
			if cgpa, ok := student["cgpa"].(float64); ok && cgpa > 0 {
				deptCgpaSum += cgpa
				deptCgpaCount++
			}
		}

		placementRate := 0.0
		if len(students) > 0 {
			placementRate = float64(deptPlaced) / float64(len(students)) * 100
		}

		avgCgpa := 0.0
		if deptCgpaCount > 0 {
			avgCgpa = deptCgpaSum / float64(deptCgpaCount)
		}

		deptSummary = append(deptSummary, gin.H{
			"department":    dept,
			"totalStudents": len(students),
			"placed":        deptPlaced,
			"unplaced":      deptUnplaced,
			"placementRate": placementRate,
			"averageCGPA":   avgCgpa,
		})
	}

	genderData := make([]gin.H, 0)
	for gender, count := range genderCount {
		genderData = append(genderData, gin.H{
			"gender": gender,
			"count":  count,
		})
	}

	type skillCount struct {
		skill string
		count int
	}
	skillsArray := make([]skillCount, 0)
	for skill, count := range skillsFrequency {
		skillsArray = append(skillsArray, skillCount{skill, count})
	}
	for i := 0; i < len(skillsArray)-1; i++ {
		for j := i + 1; j < len(skillsArray); j++ {
			if skillsArray[j].count > skillsArray[i].count {
				skillsArray[i], skillsArray[j] = skillsArray[j], skillsArray[i]
			}
		}
	}
	topSkills := make([]gin.H, 0)
	limit := 10
	if len(skillsArray) < limit {
		limit = len(skillsArray)
	}
	for i := 0; i < limit; i++ {
		topSkills = append(topSkills, gin.H{
			"skill": skillsArray[i].skill,
			"count": skillsArray[i].count,
		})
	}

	topCompanies := make([]gin.H, 0)
	for company, count := range companyHires {
		topCompanies = append(topCompanies, gin.H{
			"company": company,
			"hires":   count,
		})
	}

	roleData := make([]gin.H, 0)
	for role, count := range roleDistribution {
		roleData = append(roleData, gin.H{
			"role":  role,
			"count": count,
		})
	}

	jobRolesData := make([]gin.H, 0)
	for role, count := range jobRolesOffered {
		jobRolesData = append(jobRolesData, gin.H{
			"role":  role,
			"count": count,
		})
	}

	for i := 0; i < len(jobRolesData)-1; i++ {
		for j := i + 1; j < len(jobRolesData); j++ {
			if jobRolesData[j]["count"].(int) > jobRolesData[i]["count"].(int) {
				jobRolesData[i], jobRolesData[j] = jobRolesData[j], jobRolesData[i]
			}
		}
	}

	topJobRoles := jobRolesData
	if len(topJobRoles) > 10 {
		topJobRoles = jobRolesData[:10]
	}

	type companyRoleStats struct {
		company   string
		roleCount int
		roles     []gin.H
	}
	companyRoleList := make([]companyRoleStats, 0)
	for company, roles := range jobRolesByCompany {
		rolesList := make([]gin.H, 0)
		for role, count := range roles {
			rolesList = append(rolesList, gin.H{
				"role":  role,
				"count": count,
			})
		}
		companyRoleList = append(companyRoleList, companyRoleStats{
			company:   company,
			roleCount: len(roles),
			roles:     rolesList,
		})
	}

	for i := 0; i < len(companyRoleList)-1; i++ {
		for j := i + 1; j < len(companyRoleList); j++ {
			if companyRoleList[j].roleCount > companyRoleList[i].roleCount {
				companyRoleList[i], companyRoleList[j] = companyRoleList[j], companyRoleList[i]
			}
		}
	}

	topCompaniesByRoles := make([]gin.H, 0)
	companyLimit := 5
	if len(companyRoleList) < companyLimit {
		companyLimit = len(companyRoleList)
	}
	for i := 0; i < companyLimit; i++ {
		topCompaniesByRoles = append(topCompaniesByRoles, gin.H{
			"company":   companyRoleList[i].company,
			"roleCount": companyRoleList[i].roleCount,
			"roles":     companyRoleList[i].roles,
		})
	}

	salaryData := make([]gin.H, 0)
	for salRange, count := range salaryRanges {
		salaryData = append(salaryData, gin.H{
			"range": salRange,
			"count": count,
		})
	}

	avgCgpa := 0.0
	if cgpaCount > 0 {
		avgCgpa = cgpaSum / float64(cgpaCount)
	}

	response := gin.H{
		"reportTitle":      "College Placement & Company Analytics Report",
		"generatedAt":      time.Now(),
		"placementStats":   placementStats,
		"companyAnalytics": companyAnalytics,
		"summary": gin.H{
			"totalStudents": totalStudents,
			"placed":        placedCount,
			"unplaced":      unplacedCount,
			"placementRate": func() float64 {
				if totalStudents > 0 {
					return float64(placedCount) / float64(totalStudents) * 100
				}
				return 0.0
			}(),
			"averageCGPA":      avgCgpa,
			"totalJobPostings": totalJobPostings,
		},
		"departmentSummary":    deptSummary,
		"studentsByDepartment": studentsByDept,
		"charts": gin.H{
			"genderDistribution":          genderData,
			"topSkills":                   topSkills,
			"topCompanies":                topCompanies,
			"roleDistribution":            roleData,
			"salaryDistribution":          salaryData,
			"placementByDepartment":       deptSummary,
			"jobRolesOffered":             topJobRoles,
			"topCompaniesByRoleDiversity": topCompaniesByRoles,
		},
		"roleAnalysis": gin.H{
			"placedStudentRoles": gin.H{
				"description": "Breakdown of roles students have been placed into",
				"data":        roleData,
				"total":       len(roleDistribution),
			},
			"companyJobRoles": gin.H{
				"description": "Most common job roles companies are offering",
				"data":        topJobRoles,
				"total":       len(jobRolesOffered),
			},
			"roleGap": gin.H{
				"description":  "Analysis of role demand vs placement",
				"rolesOffered": len(jobRolesOffered),
				"rolesPlaced":  len(roleDistribution),
			},
		},
	}

	c.JSON(http.StatusOK, response)
}

func (ac *AdminHandler) GetPlacementStats(c *gin.Context) {

	filters := map[string]string{}
	if v := c.Query("from"); v != "" {
		filters["from"] = v
	}
	if v := c.Query("to"); v != "" {
		filters["to"] = v
	}
	if v := c.Query("department"); v != "" {
		filters["department"] = v
	}
	if v := c.Query("interval"); v != "" {
		filters["interval"] = v
	}
	if v := c.Query("limit"); v != "" {
		filters["limit"] = v
	}
	if v := c.Query("drives"); v != "" {
		filters["drives"] = v
	}

	if impl := ac.adminService; impl != nil {
		stats, err := impl.GetPlacementStatsWithFilters(filters)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get placement stats", "details": err.Error()})
			return
		}
		c.JSON(http.StatusOK, stats)
		return
	}
	stats, err := ac.adminService.GetPlacementStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get placement stats", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"stats": stats})
}

func (ac *AdminHandler) GetCompanyAnalytics(c *gin.Context) {
	filters := map[string]string{}
	if v := c.Query("from"); v != "" {
		filters["from"] = v
	}
	if v := c.Query("to"); v != "" {
		filters["to"] = v
	}
	if v := c.Query("limit"); v != "" {
		filters["limit"] = v
	}

	if impl := ac.adminService; impl != nil {
		analytics, err := impl.GetCompanyAnalyticsWithFilters(filters)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get company analytics", "details": err.Error()})
			return
		}
		c.JSON(http.StatusOK, analytics)
		return
	}
	analytics, err := ac.adminService.GetCompanyAnalytics()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get company analytics", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"analytics": analytics})
}
