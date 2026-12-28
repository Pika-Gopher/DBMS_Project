package placement

import (
	"errors"
	"testing"
	"time"

	"backend/models"
)

func TestCheckEligibility(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cgpa, low := 8.0, 6.0
	department, other := "CSE", "ECE"
	job := models.Job{Status: "open", ApplicationDeadline: now.Add(time.Hour), Eligibility: models.Eligibility{MinCGPA: 7, Course: []string{"CSE"}}}
	student := models.User{CGPA: &cgpa, Department: &department}
	tests := []struct {
		name    string
		job     models.Job
		student models.User
		want    error
	}{
		{"eligible", job, student, nil},
		{"closed", func() models.Job { j := job; j.Status = "closed"; return j }(), student, ErrJobClosed},
		{"no deadline", func() models.Job { j := job; j.ApplicationDeadline = time.Time{}; return j }(), student, ErrInvalidDeadline},
		{"deadline equal to now", func() models.Job { j := job; j.ApplicationDeadline = now; return j }(), student, ErrDeadlinePassed},
		{"missing cgpa", job, models.User{Department: &department}, ErrMissingCGPA},
		{"low cgpa", job, models.User{CGPA: &low, Department: &department}, ErrCGPAIneligible},
		{"missing department", job, models.User{CGPA: &cgpa}, ErrMissingDepartment},
		{"wrong department", job, models.User{CGPA: &cgpa, Department: &other}, ErrDepartmentIneligible},
		{"no restrictions", models.Job{Status: "open", ApplicationDeadline: now.Add(time.Hour)}, models.User{}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CheckEligibility(tc.job, tc.student, now); !errors.Is(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
