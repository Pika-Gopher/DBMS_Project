// Package placement contains rules for drives and applications.
package placement

import (
	"errors"
	"strings"
	"time"

	"backend/models"
)

var (
	ErrJobClosed            = errors.New("This job is not open for applications")
	ErrInvalidDeadline      = errors.New("This job does not have a valid application deadline")
	ErrDeadlinePassed       = errors.New("The application deadline has passed")
	ErrMissingCGPA          = errors.New("Add your CGPA to your profile before applying")
	ErrCGPAIneligible       = errors.New("Your CGPA does not meet this job's requirement")
	ErrMissingDepartment    = errors.New("Add your department to your profile before applying")
	ErrDepartmentIneligible = errors.New("Your department is not eligible for this job")
)

// CheckEligibility checks the agreed application criteria. Zero minimum CGPA
// and an empty course list represent no configured restriction in the existing
// Go model; the persistence mapping must be reviewed against legacy data.
func CheckEligibility(job models.Job, student models.User, now time.Time) error {
	if job.Status != "open" {
		return ErrJobClosed
	}
	if job.ApplicationDeadline.IsZero() {
		return ErrInvalidDeadline
	}
	if !now.Before(job.ApplicationDeadline) {
		return ErrDeadlinePassed
	}
	if job.Eligibility.MinCGPA > 0 {
		if student.CGPA == nil {
			return ErrMissingCGPA
		}
		if *student.CGPA < job.Eligibility.MinCGPA {
			return ErrCGPAIneligible
		}
	}
	if len(job.Eligibility.Course) > 0 {
		if student.Department == nil || strings.TrimSpace(*student.Department) == "" {
			return ErrMissingDepartment
		}
		for _, course := range job.Eligibility.Course {
			if strings.EqualFold(strings.TrimSpace(course), strings.TrimSpace(*student.Department)) {
				return nil
			}
		}
		return ErrDepartmentIneligible
	}
	return nil
}
