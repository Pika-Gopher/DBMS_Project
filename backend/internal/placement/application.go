package placement

import (
	"context"
	"errors"
	"time"

	"backend/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

var (
	ErrApplicationCheck  = errors.New("Failed to check existing applications")
	ErrAlreadyApplied    = errors.New("You have already applied for this job")
	ErrStudentNotFound   = errors.New("Could not find your user profile")
	ErrResumeOwnership   = errors.New("The provided resume does not belong to you")
	ErrJobNotFound       = errors.New("Job not found")
	ErrJobLookup         = errors.New("Failed to fetch job")
	ErrApplicationInsert = errors.New("Failed to submit application")
)

type applicationRepository interface {
	AlreadyApplied(context.Context, primitive.ObjectID, primitive.ObjectID) (bool, error)
	Student(context.Context, primitive.ObjectID) (models.User, error)
	Job(context.Context, primitive.ObjectID) (models.Job, error)
	Insert(context.Context, models.Application) error
}

type ApplicationService struct {
	repo applicationRepository
	now  func() time.Time
}

func NewApplicationService(db *mongo.Database) *ApplicationService {
	return &ApplicationService{repo: mongoApplicationRepository{db: db}, now: time.Now}
}

func (s *ApplicationService) Apply(ctx context.Context, studentID, jobID, resumeID primitive.ObjectID) error {
	applied, err := s.repo.AlreadyApplied(ctx, studentID, jobID)
	if err != nil {
		return ErrApplicationCheck
	}
	if applied {
		return ErrAlreadyApplied
	}
	student, err := s.repo.Student(ctx, studentID)
	if err != nil {
		return ErrStudentNotFound
	}
	ownsResume := false
	for _, id := range student.ActiveResumeID {
		if id == resumeID {
			ownsResume = true
			break
		}
	}
	if !ownsResume {
		return ErrResumeOwnership
	}
	job, err := s.repo.Job(ctx, jobID)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrJobNotFound
	}
	if err != nil {
		return ErrJobLookup
	}
	if err := CheckEligibility(job, student, s.now()); err != nil {
		return err
	}
	app := models.Application{ID: primitive.NewObjectID(), StudentID: studentID, JobID: jobID, ResumeID: resumeID, Status: "applied", AppliedOn: s.now()}
	if err := s.repo.Insert(ctx, app); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrAlreadyApplied
		}
		return ErrApplicationInsert
	}
	return nil
}

type mongoApplicationRepository struct{ db *mongo.Database }

func (r mongoApplicationRepository) AlreadyApplied(ctx context.Context, student, job primitive.ObjectID) (bool, error) {
	n, err := r.db.Collection("applications").CountDocuments(ctx, bson.M{"student_id": student, "job_id": job})
	return n > 0, err
}
func (r mongoApplicationRepository) Student(ctx context.Context, id primitive.ObjectID) (models.User, error) {
	var user models.User
	err := r.db.Collection("users").FindOne(ctx, bson.M{"_id": id}).Decode(&user)
	return user, err
}
func (r mongoApplicationRepository) Job(ctx context.Context, id primitive.ObjectID) (models.Job, error) {
	var job models.Job
	err := r.db.Collection("jobs").FindOne(ctx, bson.M{"_id": id}).Decode(&job)
	return job, err
}
func (r mongoApplicationRepository) Insert(ctx context.Context, app models.Application) error {
	_, err := r.db.Collection("applications").InsertOne(ctx, app)
	return err
}
