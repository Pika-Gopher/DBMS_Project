package identity

import (
	"backend/internal/platform"
	"backend/models"
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

type AdminHandler struct{ adminService *AdminService }

func NewAdminHandler(db *mongo.Database) *AdminHandler {
	return &AdminHandler{adminService: NewAdminService(db)}
}

// UpdateUser lets an administrator change supported account fields without
// exposing password hashes or touching ML-owned resume links.
func (ac *AdminHandler) UpdateUser(c *gin.Context) {
	target, err := primitive.ObjectIDFromHex(c.Param("userId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}
	var req struct {
		FirstName       *string   `json:"firstName"`
		LastName        *string   `json:"lastName"`
		Email           *string   `json:"email"`
		Department      *string   `json:"department"`
		Gender          *string   `json:"gender"`
		RollNumber      *string   `json:"rollNumber"`
		CGPA            *float64  `json:"cgpa"`
		Skills          *[]string `json:"skills"`
		PlacementStatus *string   `json:"placedStatus"`
		Role            *string   `json:"role"`
		Password        *string   `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}
	fields := bson.M{}
	if req.FirstName != nil {
		fields["firstName"] = *req.FirstName
	}
	if req.LastName != nil {
		fields["lastName"] = *req.LastName
	}
	if req.Email != nil {
		email := strings.TrimSpace(*req.Email)
		parsed, err := mail.ParseAddress(email)
		if err != nil || parsed.Address != email || parsed.Name != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid email"})
			return
		}
		fields["email"] = email
	}
	if req.Department != nil {
		fields["department"] = *req.Department
	}
	if req.Gender != nil {
		fields["gender"] = *req.Gender
	}
	if req.RollNumber != nil {
		fields["rollNumber"] = *req.RollNumber
	}
	if req.CGPA != nil {
		if *req.CGPA < 0 || *req.CGPA > 10 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "CGPA must be between 0 and 10"})
			return
		}
		fields["cgpa"] = *req.CGPA
	}
	if req.Skills != nil {
		fields["skills"] = *req.Skills
	}
	if req.PlacementStatus != nil {
		fields["placedStatus"] = *req.PlacementStatus
	}
	if req.Role != nil {
		switch *req.Role {
		case "admin", "tpo", "student", "rec":
			fields["role"] = *req.Role
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid role"})
			return
		}
	}
	if req.Password != nil {
		if len(*req.Password) < 6 || len(*req.Password) > 72 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Password must be between 6 and 72 bytes"})
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*req.Password), bcrypt.DefaultCost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to secure password"})
			return
		}
		fields["passwordHash"] = string(hash)
		fields["credentialVersion"] = primitive.NewObjectID()
	}
	if len(fields) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No supported changes provided"})
		return
	}
	actorHex, _ := c.Get("userID")
	actor, _ := primitive.ObjectIDFromHex(actorHex.(string))
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	err = platform.AuditedAdminUpdate(ctx, ac.adminService.UserCollection().Database(), "users", target, actor, fields)
	if errors.Is(err, platform.ErrAdminTargetNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update user"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "User updated successfully"})
}
func (ac *AdminHandler) AddStudent(c *gin.Context) {
	var studentData map[string]interface{}
	if err := c.ShouldBindJSON(&studentData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request", "details": err.Error()})
		return
	}
	err := ac.adminService.AddStudent(studentData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add student", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Student added successfully"})
}

func (ac *AdminHandler) AddStudentsBatch(c *gin.Context) {
	var req struct {
		CSVUrl string `json:"csvUrl"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.CSVUrl == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing or invalid csvUrl"})
		return
	}
	err := ac.adminService.AddStudentsBatch(req.CSVUrl)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add students batch", "details": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Batch of students added successfully"})
}

func (ac *AdminHandler) GetStudents(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	filter := make(map[string]interface{})
	filter["role"] = "student"

	if dept := c.Query("department"); dept != "" {
		filter["department"] = dept
	}
	if status := c.Query("placedStatus"); status != "" {
		filter["placedStatus"] = status
	}

	search := c.Query("search")
	if search != "" {
		filter["$or"] = []map[string]interface{}{
			{"firstName": map[string]interface{}{"$regex": search, "$options": "i"}},
			{"lastName": map[string]interface{}{"$regex": search, "$options": "i"}},
			{"rollNumber": map[string]interface{}{"$regex": search, "$options": "i"}},
			{"email": map[string]interface{}{"$regex": search, "$options": "i"}},
		}
	}

	limit := int64(0)
	page := int64(0)
	if l := c.Query("limit"); l != "" {
		if v, err := strconv.ParseInt(l, 10, 64); err == nil {
			limit = v
		}
	}
	if p := c.Query("page"); p != "" {
		if v, err := strconv.ParseInt(p, 10, 64); err == nil {
			page = v
		}
	}

	userCol := ac.adminService.UserCollection()
	var cursor *mongo.Cursor
	var err error
	if limit > 0 {
		opts := options.Find().SetLimit(limit).SetSkip(page * limit)
		cursor, err = userCol.Find(ctx, filter, opts)
	} else {
		cursor, err = userCol.Find(ctx, filter)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch students", "details": err.Error()})
		return
	}
	defer cursor.Close(ctx)

	var rawStudents []bson.M
	if err := cursor.All(ctx, &rawStudents); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode students", "details": err.Error()})
		return
	}

	total := len(rawStudents)
	placed := 0
	shortlisted := 0
	interviewed := 0

	studentsOut := make([]gin.H, 0, total)
	for _, s := range rawStudents {
		ps := "Unplaced"
		if p, ok := s["placedStatus"].(string); ok && p != "" {
			ps = p
		}
		if ps == "Placed" {
			placed++
		}
		if v, ok := s["shortlistedCount"].(int); ok && v > 0 {
			shortlisted += v
		}
		if v, ok := s["interviewedCount"].(int); ok && v > 0 {
			interviewed += v
		}

		studentsOut = append(studentsOut, gin.H{
			"id":           s["_id"],
			"firstName":    s["firstName"],
			"lastName":     s["lastName"],
			"email":        s["email"],
			"rollNumber":   s["rollNumber"],
			"department":   s["department"],
			"placedStatus": ps,
		})
	}

	companyCount, _ := ac.adminService.UserCollection().Database().Collection("companies").CountDocuments(ctx, bson.M{})
	applicationCount, _ := ac.adminService.UserCollection().Database().Collection("applications").CountDocuments(ctx, bson.M{})

	c.JSON(http.StatusOK, gin.H{
		"students": studentsOut,
		"statistics": gin.H{
			"totalReturned": total,
			"placed":        placed,
			"shortlisted":   shortlisted,
			"interviewed":   interviewed,
			"companies":     companyCount,
			"applications":  applicationCount,
		},
	})
}

func (ac *AdminHandler) GetAllTPOs(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	filter := bson.M{"role": "tpo"}

	if dept := c.Query("department"); dept != "" {
		filter["department"] = dept
	}

	search := c.Query("search")
	if search != "" {
		filter["$or"] = []bson.M{
			{"firstName": bson.M{"$regex": search, "$options": "i"}},
			{"lastName": bson.M{"$regex": search, "$options": "i"}},
			{"email": bson.M{"$regex": search, "$options": "i"}},
		}
	}

	userCol := ac.adminService.UserCollection()
	cursor, err := userCol.Find(ctx, filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch TPOs", "details": err.Error()})
		return
	}
	defer cursor.Close(ctx)

	var tpos []gin.H
	for cursor.Next(ctx) {
		var tpo models.User
		if err := cursor.Decode(&tpo); err != nil {
			continue
		}

		studentCount := int64(0)
		if tpo.Department != nil {
			studentCount, _ = userCol.CountDocuments(ctx, bson.M{
				"role":       "student",
				"department": *tpo.Department,
			})
		}

		tpos = append(tpos, gin.H{
			"id":             tpo.ID,
			"firstName":      tpo.FirstName,
			"lastName":       tpo.LastName,
			"email":          tpo.Email,
			"department":     tpo.Department,
			"gender":         tpo.Gender,
			"qualifications": tpo.Qualifications,
			"createdAt":      tpo.CreatedAt,
			"studentCount":   studentCount,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"tpos":  tpos,
		"total": len(tpos),
	})
}

func (ac *AdminHandler) AddTPO(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var req struct {
		FirstName      string                 `json:"firstName" binding:"required"`
		LastName       string                 `json:"lastName" binding:"required"`
		Email          string                 `json:"email" binding:"required,email"`
		Password       string                 `json:"password" binding:"required,min=6"`
		Department     string                 `json:"department" binding:"required"`
		Gender         *string                `json:"gender"`
		Qualifications []models.Qualification `json:"qualifications"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request data", "details": err.Error()})
		return
	}

	userCol := ac.adminService.UserCollection()
	existingUser, _ := userCol.CountDocuments(ctx, bson.M{"email": req.Email})
	if existingUser > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "Email already exists"})
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to hash password"})
		return
	}

	newTPO := models.User{
		ID:             primitive.NewObjectID(),
		FirstName:      req.FirstName,
		LastName:       req.LastName,
		Email:          req.Email,
		PasswordHash:   string(hashedPassword),
		Role:           "tpo",
		Department:     &req.Department,
		Gender:         req.Gender,
		Qualifications: req.Qualifications,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
		Notifications:  []models.Notification{},
	}

	_, err = userCol.InsertOne(ctx, newTPO)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create TPO", "details": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "TPO created successfully",
		"tpo": gin.H{
			"id":         newTPO.ID,
			"firstName":  newTPO.FirstName,
			"lastName":   newTPO.LastName,
			"email":      newTPO.Email,
			"department": newTPO.Department,
		},
	})
}
