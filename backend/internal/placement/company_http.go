package placement

import (
	"backend/models"
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type CompanyController struct {
	companyService *CompanyServiceImpl
}

func NewCompanyController(db *mongo.Database) *CompanyController {
	return &CompanyController{
		companyService: NewCompanyService(db),
	}
}

func (cc *CompanyController) GetAllCompanies(c *gin.Context) {
	companies, err := cc.companyService.GetAllCompanies(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch companies", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"companies": companies})
}

func (cc *CompanyController) AddCompanyWithRecruiters(c *gin.Context) {
	var req struct {
		Name        string `json:"name"`
		Website     string `json:"website"`
		Industry    string `json:"industry"`
		Description string `json:"description"`
		Recruiters  []struct {
			FirstName string `json:"firstName"`
			LastName  string `json:"lastName"`
			Email     string `json:"email"`
			Password  string `json:"password"`
		} `json:"recruiters"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request", "details": err.Error()})
		return
	}
	if len(req.Recruiters) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "At least one recruiter required"})
		return
	}
	for _, recruiter := range req.Recruiters {
		if len(recruiter.Password) < 6 || len([]byte(recruiter.Password)) > 72 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Recruiter password must be between 6 and 72 bytes"})
			return
		}
	}

	company := &models.Company{
		Name:        req.Name,
		Website:     req.Website,
		Industry:    req.Industry,
		Description: req.Description,
	}
	recruiterIDs := []string{}
	recruiters := make([]map[string]interface{}, 0, len(req.Recruiters))
	for _, r := range req.Recruiters {
		recruiter := map[string]interface{}{
			"firstName": r.FirstName,
			"lastName":  r.LastName,
			"email":     r.Email,
			"password":  r.Password,
			"role":      "rec",
		}
		recruiters = append(recruiters, recruiter)
		recruiterIDs = append(recruiterIDs, r.Email)
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	companyID, err := cc.companyService.CreateCompanyWithRecruiters(ctx, company, recruiters)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create company and recruiters"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"companyId": companyID.Hex(), "recruiters": recruiterIDs})
}

func (cc *CompanyController) AddRecruiterToCompany(c *gin.Context) {
	companyIDHex := c.Param("id")
	companyID, err := primitive.ObjectIDFromHex(companyIDHex)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid company ID"})
		return
	}
	var req struct {
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
		Email     string `json:"email"`
		Password  string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request", "details": err.Error()})
		return
	}
	if len(req.Password) < 6 || len([]byte(req.Password)) > 72 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Recruiter password must be between 6 and 72 bytes"})
		return
	}
	recruiter := map[string]interface{}{
		"firstName": req.FirstName,
		"lastName":  req.LastName,
		"email":     req.Email,
		"password":  req.Password,
		"role":      "rec",
		"companyId": companyID.Hex(),
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	err = cc.companyService.AddRecruiterToCompany(ctx, companyID, recruiter)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Company not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add recruiter", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Recruiter added", "email": req.Email})
}
