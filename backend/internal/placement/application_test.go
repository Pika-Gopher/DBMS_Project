package placement

import (
	"context"
	"errors"
	"testing"
	"time"

	"backend/models"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type fakeApplications struct {
	applied  bool
	student  models.User
	job      models.Job
	jobErr   error
	inserted *models.Application
}

func (f *fakeApplications) AlreadyApplied(context.Context, primitive.ObjectID, primitive.ObjectID) (bool, error) {
	return f.applied, nil
}
func (f *fakeApplications) Student(context.Context, primitive.ObjectID) (models.User, error) {
	return f.student, nil
}
func (f *fakeApplications) Job(context.Context, primitive.ObjectID) (models.Job, error) {
	return f.job, f.jobErr
}
func (f *fakeApplications) Insert(_ context.Context, app models.Application) error {
	f.inserted = &app
	return nil
}

func TestApplicationService(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	studentID, jobID, resumeID := primitive.NewObjectID(), primitive.NewObjectID(), primitive.NewObjectID()
	for _, tc := range []struct {
		name  string
		setup func(*fakeApplications)
		want  error
	}{
		{"success", func(f *fakeApplications) {}, nil},
		{"duplicate", func(f *fakeApplications) { f.applied = true }, ErrAlreadyApplied},
		{"unowned resume", func(f *fakeApplications) { f.student.ActiveResumeID = nil }, ErrResumeOwnership},
		{"missing job", func(f *fakeApplications) { f.jobErr = mongo.ErrNoDocuments }, ErrJobNotFound},
		{"closed job", func(f *fakeApplications) { f.job.Status = "closed" }, ErrJobClosed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeApplications{student: models.User{ActiveResumeID: []primitive.ObjectID{resumeID}}, job: models.Job{Status: "open", ApplicationDeadline: now.Add(time.Hour)}}
			tc.setup(f)
			svc := ApplicationService{repo: f, now: func() time.Time { return now }}
			err := svc.Apply(context.Background(), studentID, jobID, resumeID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.want != nil && f.inserted != nil {
				t.Fatal("failed application was inserted")
			}
			if tc.want == nil && (f.inserted == nil || f.inserted.StudentID != studentID || f.inserted.JobID != jobID || f.inserted.ResumeID != resumeID || f.inserted.Status != "applied") {
				t.Fatalf("unexpected application: %+v", f.inserted)
			}
		})
	}
}
