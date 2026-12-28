package placement

import (
	"context"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"net/http"
	"time"
)

type StudentApplicationsHandler struct{ ApplicationCollection *mongo.Collection }

func NewStudentApplicationsHandler(db *mongo.Database) *StudentApplicationsHandler {
	return &StudentApplicationsHandler{ApplicationCollection: db.Collection("applications")}
}

type ApplicationDetails struct {
	ID          primitive.ObjectID `bson:"_id" json:"id"`
	StudentID   primitive.ObjectID `bson:"student_id" json:"studentId"`
	AppliedOn   time.Time          `bson:"applied_on" json:"appliedOn"`
	Status      string             `bson:"status" json:"status"`
	CompanyName string             `json:"companyName"`
	Role        string             `json:"role"`
}

func (sc *StudentApplicationsHandler) GetMyApplications(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	studentID, _ := primitive.ObjectIDFromHex(userIDHex.(string))

	pipeline := mongo.Pipeline{

		{{Key: "$match", Value: bson.D{{Key: "student_id", Value: studentID}}}},

		{{Key: "$lookup", Value: bson.D{
			{Key: "from", Value: "jobs"},
			{Key: "localField", Value: "job_id"},
			{Key: "foreignField", Value: "_id"},
			{Key: "as", Value: "jobDetails"},
		}}},

		{{Key: "$unwind", Value: "$jobDetails"}},

		{{Key: "$project", Value: bson.D{
			{Key: "_id", Value: 1},
			{Key: "student_id", Value: 1},
			{Key: "applied_on", Value: 1},
			{Key: "status", Value: 1},
			{Key: "companyName", Value: "$jobDetails.company_name.name"},
			{Key: "role", Value: "$jobDetails.position"},
		}}},
	}

	cursor, err := sc.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch applications"})
		return
	}

	var results []ApplicationDetails
	if err = cursor.All(ctx, &results); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode application data"})
		return
	}

	c.JSON(http.StatusOK, results)
}

func (sc *StudentApplicationsHandler) GetApplicationDetails(c *gin.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	userIDHex, _ := c.Get("userID")
	studentID, err := primitive.ObjectIDFromHex(userIDHex.(string))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	applicationID := c.Param("applicationId")
	applicationObjectID, err := primitive.ObjectIDFromHex(applicationID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid application ID"})
		return
	}

	pipeline := mongo.Pipeline{

		{{Key: "$match", Value: bson.D{
			{Key: "_id", Value: applicationObjectID},
			{Key: "student_id", Value: studentID},
		}}},

		{{Key: "$lookup", Value: bson.D{
			{Key: "from", Value: "jobs"},
			{Key: "localField", Value: "job_id"},
			{Key: "foreignField", Value: "_id"},
			{Key: "as", Value: "jobDetails"},
		}}},
		{{Key: "$unwind", Value: "$jobDetails"}},

		{{Key: "$lookup", Value: bson.D{
			{Key: "from", Value: "users"},
			{Key: "localField", Value: "student_id"},
			{Key: "foreignField", Value: "_id"},
			{Key: "as", Value: "studentDetails"},
		}}},
		{{Key: "$unwind", Value: "$studentDetails"}},

		{{Key: "$lookup", Value: bson.D{
			{Key: "from", Value: "resumes"},
			{Key: "localField", Value: "resume_id"},
			{Key: "foreignField", Value: "_id"},
			{Key: "as", Value: "resumes"},
		}}},

		{{Key: "$project", Value: bson.D{
			{Key: "_id", Value: 1},
			{Key: "status", Value: 1},
			{Key: "applied_on", Value: 1},
			{Key: "updated_on", Value: 1},
			{Key: "remarks", Value: 1},

			{Key: "student", Value: bson.D{
				{Key: "_id", Value: "$studentDetails._id"},
				{Key: "firstName", Value: "$studentDetails.firstName"},
				{Key: "lastName", Value: "$studentDetails.lastName"},
				{Key: "email", Value: "$studentDetails.email"},
				{Key: "phone", Value: "$studentDetails.phone"},
				{Key: "department", Value: "$studentDetails.department"},
				{Key: "year", Value: "$studentDetails.year"},
				{Key: "cgpa", Value: "$studentDetails.cgpa"},
				{Key: "skills", Value: "$studentDetails.skills"},
				{Key: "enrollmentNo", Value: "$studentDetails.enrollmentNo"},
			}},

			{Key: "job", Value: bson.D{
				{Key: "_id", Value: "$jobDetails._id"},
				{Key: "position", Value: "$jobDetails.position"},
				{Key: "companyName", Value: "$jobDetails.company_name.name"},
				{Key: "companyId", Value: "$jobDetails.company_name.companyId"},
				{Key: "jobType", Value: "$jobDetails.job_type"},
				{Key: "location", Value: "$jobDetails.location"},
				{Key: "description", Value: "$jobDetails.description"},
				{Key: "salary", Value: "$jobDetails.salary"},
				{Key: "applicationDeadline", Value: "$jobDetails.application_deadline"},
				{Key: "eligibilityCriteria", Value: "$jobDetails.eligibility_criteria"},
				{Key: "requiredSkills", Value: "$jobDetails.required_skills"},
				{Key: "createdAt", Value: "$jobDetails.created_at"},
			}},

			{Key: "resumes", Value: bson.D{
				{Key: "$map", Value: bson.D{
					{Key: "input", Value: "$resumes"},
					{Key: "as", Value: "resume"},
					{Key: "in", Value: bson.D{
						{Key: "_id", Value: "$$resume._id"},
						{Key: "fileName", Value: "$$resume.file_name"},
						{Key: "fileUrl", Value: "$$resume.file_url"},
						{Key: "uploadedAt", Value: "$$resume.uploaded_at"},
					}},
				}},
			}},
		}}},
	}

	cursor, err := sc.ApplicationCollection.Aggregate(ctx, pipeline)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch application details"})
		return
	}

	var results []bson.M
	if err = cursor.All(ctx, &results); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to decode application data"})
		return
	}

	if len(results) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Application not found or you don't have access"})
		return
	}

	c.JSON(http.StatusOK, results[0])
}
