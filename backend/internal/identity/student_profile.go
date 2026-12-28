package identity

import (
	"context"
	"net/http"
	"time"

	"backend/models"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type StudentController struct {
	UserCollection   *mongo.Collection
	ResumeCollection *mongo.Collection
}

func NewStudentController(db *mongo.Database) *StudentController {
	return &StudentController{
		UserCollection:   db.Collection("users"),
		ResumeCollection: db.Collection("resumes"),
	}
}

func (sc *StudentController) GetMyProfile(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	userIDHex, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Could not retrieve user ID from token"})
		return
	}

	objectID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID format"})
		return
	}

	var user models.User
	err = sc.UserCollection.FindOne(ctx, bson.M{"_id": objectID}).Decode(&user)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User profile not found"})
		return
	}

	var resumesList []gin.H

	if len(user.ActiveResumeID) > 0 {
		cursor, err := sc.ResumeCollection.Find(ctx, bson.M{"_id": bson.M{"$in": user.ActiveResumeID}})
		if err == nil {
			var fetched []models.Resume
			if err = cursor.All(ctx, &fetched); err == nil {
				resumeMap := make(map[primitive.ObjectID]models.Resume)
				for _, r := range fetched {
					resumeMap[r.ID] = r
				}

				for _, rid := range user.ActiveResumeID {
					if r, ok := resumeMap[rid]; ok {
						resumesList = append(resumesList, gin.H{
							"id":         r.ID,
							"ResumeName": r.ResumeName,
							"fileURL":    r.FileURL,
							"uploadedAt": r.UploadedAt,
							"skills":     r.ParsedData.Skills,
						})
					}
				}
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch resumes"})
				return
			}
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch resumes"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"id":         user.ID,
		"firstName":  user.FirstName,
		"lastName":   user.LastName,
		"email":      user.Email,
		"role":       user.Role,
		"department": user.Department,
		"cgpa":       user.CGPA,
		"skills":     user.Skills,
		"rollNumber": user.RollNumber,
		"resumes":    resumesList,
	})
}
