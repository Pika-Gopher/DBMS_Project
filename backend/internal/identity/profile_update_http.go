package identity

import (
	"context"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"net/http"
	"strconv"
	"time"
)

type ProfileHandler struct{ UserCollection *mongo.Collection }
type UpdateSkillsRequest struct {
	Skills []string `json:"skills" binding:"required"`
}

func NewProfileHandler(db *mongo.Database) *ProfileHandler {
	return &ProfileHandler{UserCollection: db.Collection("users")}
}
func (dc *ProfileHandler) UpdateSkills(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	role, exists := c.Get("userRole")
	if !exists || c.Param("role") != role {
		c.JSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this role's data"})
		return
	}

	userIDHex, _ := c.Get("userID")
	studentID, _ := primitive.ObjectIDFromHex(userIDHex.(string))

	var req UpdateSkillsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	update := bson.M{
		"$set": bson.M{
			"skills": req.Skills,
		},
	}

	_, err := dc.UserCollection.UpdateByID(ctx, studentID, update)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update skills in the database"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Skills updated successfully", "skills": req.Skills})
}

func (dc *ProfileHandler) SearchStudents(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	department, ok := TPODepartment(c, ctx, dc.UserCollection)
	if !ok {
		return
	}

	searchQuery := c.Query("q")
	requestedDepartment := c.Query("department")
	if requestedDepartment != "" && requestedDepartment != department {
		c.JSON(http.StatusForbidden, gin.H{"error": "You are not authorized to access this department"})
		return
	}
	limit := c.DefaultQuery("limit", "20")

	limitInt := 20
	if l, err := strconv.Atoi(limit); err == nil && l > 0 && l <= 100 {
		limitInt = l
	}

	filter := bson.M{"role": "student", "department": department}

	if searchQuery != "" {

		searchRegex := bson.M{"$regex": searchQuery, "$options": "i"}
		filter["$or"] = []bson.M{
			{"firstName": searchRegex},
			{"lastName": searchRegex},
			{"email": searchRegex},
			{"rollNumber": searchRegex},
		}
	}

	findOptions := options.Find().
		SetLimit(int64(limitInt)).
		SetProjection(bson.M{
			"_id":        1,
			"firstName":  1,
			"lastName":   1,
			"email":      1,
			"rollNumber": 1,
			"department": 1,
			"cgpa":       1,
		}).
		SetSort(bson.D{
			{Key: "firstName", Value: 1},
			{Key: "lastName", Value: 1},
		})

	cursor, err := dc.UserCollection.Find(ctx, filter, findOptions)
	if err != nil {

		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to search students",
			"details": err.Error(),
			"filter":  filter,
		})
		return
	}

	var students []bson.M
	if err = cursor.All(ctx, &students); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode student results"})
		return
	}

	totalCount, err := dc.UserCollection.CountDocuments(ctx, filter)
	if err != nil {
		totalCount = int64(len(students))
	}

	c.JSON(http.StatusOK, gin.H{
		"students":    students,
		"total":       totalCount,
		"limit":       limitInt,
		"hasMore":     totalCount > int64(len(students)),
		"searchQuery": searchQuery,
		"department":  department,
	})
}
