package placement

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

const maxResumeFiles = 50
const maxResumeBytes = 5 << 20
const maxArchiveBytes = 50 << 20

type ResumeEntry struct {
	ID  primitive.ObjectID `bson:"_id"`
	URL string             `bson:"file_url"`
}

// ShortlistedResumes returns only resumes belonging to applicants for this company.
func ShortlistedResumes(ctx context.Context, db *mongo.Database, company primitive.ObjectID) ([]ResumeEntry, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"status": "shortlisted"}}},
		{{Key: "$lookup", Value: bson.M{"from": "jobs", "localField": "job_id", "foreignField": "_id", "as": "job"}}},
		{{Key: "$unwind", Value: "$job"}},
		{{Key: "$match", Value: bson.M{"job.company_name.companyId": company}}},
		{{Key: "$lookup", Value: bson.M{"from": "resumes", "localField": "resume_id", "foreignField": "_id", "as": "resume"}}},
		{{Key: "$unwind", Value: "$resume"}},
		{{Key: "$match", Value: bson.M{"$expr": bson.M{"$and": bson.A{
			bson.M{"$eq": bson.A{bson.M{"$type": "$student_id"}, "objectId"}},
			bson.M{"$eq": bson.A{bson.M{"$type": "$resume.student_id"}, "objectId"}},
			bson.M{"$eq": bson.A{"$student_id", "$resume.student_id"}},
		}}}}},
		{{Key: "$group", Value: bson.M{"_id": "$resume._id", "file_url": bson.M{"$first": "$resume.file_url"}}}},
		{{Key: "$limit", Value: maxResumeFiles + 1}},
	}
	cursor, err := db.Collection("applications").Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var entries []ResumeEntry
	if err := cursor.All(ctx, &entries); err != nil {
		return nil, err
	}
	if len(entries) > maxResumeFiles {
		return nil, fmt.Errorf("too many shortlisted resumes; maximum is %d", maxResumeFiles)
	}
	return entries, nil
}

func validateResumeURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || !strings.EqualFold(u.Hostname(), "res.cloudinary.com") || (u.Port() != "" && u.Port() != "443") {
		return fmt.Errorf("unsupported resume URL")
	}
	return nil
}

// ResumeArchive uses an allowlisted HTTPS host, bounded downloads and no
// filesystem writes. It fails the whole archive if a resume cannot be fetched.
func ResumeArchive(ctx context.Context, entries []ResumeEntry, transport http.RoundTripper) ([]byte, error) {
	if len(entries) > maxResumeFiles {
		return nil, fmt.Errorf("too many resumes")
	}
	client := &http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects")
		}
		return validateResumeURL(req.URL.String())
	}}
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	total := 0
	for _, entry := range entries {
		if entry.ID.IsZero() {
			return nil, fmt.Errorf("invalid resume ID")
		}
		if err := validateResumeURL(entry.URL); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, entry.URL, nil)
		if err != nil {
			return nil, fmt.Errorf("invalid resume URL")
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("resume download failed")
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("resume download failed")
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResumeBytes+1))
		resp.Body.Close()
		if readErr != nil || len(data) > maxResumeBytes {
			return nil, fmt.Errorf("resume exceeds size limit or could not be read")
		}
		total += len(data)
		if total > maxArchiveBytes {
			return nil, fmt.Errorf("resume archive exceeds size limit")
		}
		file, err := writer.Create("resume-" + entry.ID.Hex() + ".pdf")
		if err != nil {
			return nil, err
		}
		if _, err := file.Write(data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
